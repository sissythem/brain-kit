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

// useHome points HOME at a fresh directory with one compartment, acme, and clears the profile.
func useHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	configDir := filepath.Join(home, ".claude-acme")
	require.NoError(t, os.MkdirAll(configDir, 0o700))
	manifest := "name = \"acme\"\nvault = \"/v/acme\"\nkind = \"work\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "brain.toml"), []byte(manifest), 0o600))
	return home
}

func TestRunListPrintsOneLinePerCompartment(t *testing.T) {
	home := useHome(t)
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"list"}, &stdout, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "acme             kind=work      config="+home+"/.claude-acme vault=/v/acme\n", stdout.String())
}

func TestRunPathPrintsTheProfilesVault(t *testing.T) {
	home := useHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude-acme"))
	var stdout bytes.Buffer

	err := run(context.Background(), []string{"path"}, &stdout, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "/v/acme\n", stdout.String())
}

func TestRunPathOutsideACompartmentSaysWhy(t *testing.T) {
	useHome(t)
	t.Chdir(t.TempDir())

	err := run(context.Background(), []string{"path"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.ErrorContains(t, err, "no compartment active")
}
