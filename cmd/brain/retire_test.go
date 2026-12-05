package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// retireHome points HOME and the XDG folders at t.TempDir(), writes the compartment acme in it,
// and puts on PATH a tmux stub that records each kill-session. It returns the home folder and the
// record of kills. Nothing in it can reach the real home folder or a real tmux session.
func retireHome(t *testing.T) (home, killed string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("BRAIN_KIT_ROOT", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	writeRetireFile(t, filepath.Join(home, ".claude-acme", "brain.toml"),
		"name = \"acme\"\nvault = \""+filepath.Join(home, "brains", "acme", "vault")+"\"\ntmux_prefix = \"a-\"\n")
	writeRetireFile(t, filepath.Join(home, "brains", "acme", "vault", "index.md"), "# acme\n")

	stubs := t.TempDir()
	killed = filepath.Join(stubs, "killed")
	script := "#!/bin/sh\ncase \"$1\" in\n  list-sessions) printf 'a-billing\\n' ;;\n  kill-session) printf '%s\\n' \"$3\" >>\"" + killed + "\" ;;\nesac\n"
	require.NoError(t, os.WriteFile(filepath.Join(stubs, "tmux"), []byte(script), 0o700))
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	return home, killed
}

func writeRetireFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestParseRetireArgsReadsTheNameAndConfirmation(t *testing.T) {
	tests := map[string]struct {
		args []string
		want retireArgs
	}{
		"name only":     {[]string{"acme"}, retireArgs{name: "acme"}},
		"name then yes": {[]string{"acme", "--yes"}, retireArgs{name: "acme", confirmed: true}},
		"yes then name": {[]string{"--yes", "acme"}, retireArgs{name: "acme", confirmed: true}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := parseRetireArgs(tt.args)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseRetireArgsRefusesBadArguments(t *testing.T) {
	tests := map[string]struct {
		args    []string
		wantErr string
	}{
		"no name":        {[]string{"--yes"}, "usage: brain retire <name> [--yes]"},
		"unknown option": {[]string{"acme", "--force"}, "unknown option for retire: --force"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseRetireArgs(tt.args)

			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestRunRetireWithoutYesOnlyPrintsThePlan(t *testing.T) {
	home, killed := retireHome(t)
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"retire", "acme"}, &stdout, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Contains(t, stdout.String(), "Retiring compartment acme would delete:\n  "+filepath.Join(home, ".claude-acme")+"\n")
	assert.Contains(t, stdout.String(), "\nNothing deleted. Re-run with --yes to delete the paths above.\n")
	// Nothing was deleted.
	assert.FileExists(t, filepath.Join(home, ".claude-acme", "brain.toml"))
	assert.FileExists(t, filepath.Join(home, "brains", "acme", "vault", "index.md"))
	assert.NoFileExists(t, killed)
}

func TestRunRetireWithYesDeletesTheCompartment(t *testing.T) {
	home, killed := retireHome(t)
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"retire", "acme", "--yes"}, &stdout, &bytes.Buffer{})

	require.NoError(t, err)
	assert.NoDirExists(t, filepath.Join(home, ".claude-acme"))
	assert.NoDirExists(t, filepath.Join(home, "brains", "acme"))
	assert.Contains(t, stdout.String(), "Compartment acme deleted. Still to do by hand:\n")
	content, err := os.ReadFile(killed)
	require.NoError(t, err)
	assert.Equal(t, "=a-billing\n", string(content))
}

func TestRunRetireRefusesTheDefaultConfigDir(t *testing.T) {
	home, killed := retireHome(t)
	writeRetireFile(t, filepath.Join(home, ".claude", "brain.toml"),
		"name = \"base\"\nvault = \""+filepath.Join(home, "brains", "base", "vault")+"\"\n")
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"retire", "base", "--yes"}, &stdout, &bytes.Buffer{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "refusing to retire 'base': it would delete protected path")
	assert.Empty(t, stdout.String())
	assert.FileExists(t, filepath.Join(home, ".claude", "brain.toml"))
	assert.NoFileExists(t, killed)
}

func TestRunRetireRefusesTheBrainKitCheckout(t *testing.T) {
	home, _ := retireHome(t)
	checkout := filepath.Join(home, "brain-kit")
	writeRetireFile(t, filepath.Join(checkout, "bin", "brain"), "")
	t.Setenv("BRAIN_KIT_ROOT", checkout)
	writeRetireFile(t, filepath.Join(home, ".claude-kit", "brain.toml"), "name = \"kit\"\nvault = \""+checkout+"\"\n")

	err := run(context.Background(), []string{"retire", "kit", "--yes"}, &bytes.Buffer{}, &bytes.Buffer{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "protected path")
	assert.FileExists(t, filepath.Join(checkout, "bin", "brain"))
}

func TestRunRetireOfAnUnknownCompartmentNamesIt(t *testing.T) {
	retireHome(t)

	err := run(context.Background(), []string{"retire", "nobody"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.EqualError(t, err, "no compartment named 'nobody'")
}
