package hook

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/search"
)

// newHome creates a home with one work compartment, acme, whose default profile is load, and
// returns the home and acme's code root. The golden files in tests/golden cover the full output;
// these tests cover what they cannot.
func newHome(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	configDir := filepath.Join(home, ".claude-acme")
	codeRoot := filepath.Join(home, "code", "acme")
	vault := filepath.Join(home, "brains", "acme", "vault")
	for _, dir := range []string{configDir, codeRoot, filepath.Join(vault, "00-home")} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(vault, "00-home", "top-of-mind.md"), []byte("# Top of mind\n"), 0o600))
	manifest := fmt.Sprintf("name = \"acme\"\nvault = %q\nkind = \"work\"\ncode_roots = [%q]\ndefault_profile = \"load\"\n", vault, codeRoot)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "brain.toml"), []byte(manifest), 0o600))
	return home, codeRoot
}

func startEnv(home, workingDir string) Env {
	return Env{
		Finder: compartment.NewFinder(home, filepath.Join(home, ".claude")),
		NewSearcher: func(m compartment.Manifest) search.Searcher {
			return search.New(search.Config{Name: m.Name, Vault: m.Vault})
		},
		WorkingDir: workingDir,
	}
}

func TestSessionStartOutsideCompartmentsPrintsNothing(t *testing.T) {
	home, _ := newHome(t)
	var out bytes.Buffer

	err := SessionStart(context.Background(), startEnv(home, home), strings.NewReader(`{"cwd":"`+home+`"}`), &out)

	require.NoError(t, err)
	assert.Empty(t, out.String())
}

func TestSessionStartWithInputItCannotReadStillGivesTheContext(t *testing.T) {
	home, codeRoot := newHome(t)
	var out bytes.Buffer

	err := SessionStart(context.Background(), startEnv(home, codeRoot), strings.NewReader("not json"), &out)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "# Brain: acme\n")
	assert.Contains(t, out.String(), "Session id: unknown\n")
	assert.Contains(t, out.String(), "## Where content from this compartment may go")
}

func TestSessionStartAsksBeforeNotingOnlyWhenNotesMergeUnreviewed(t *testing.T) {
	for mode, asks := range map[compartment.SyncMode]bool{
		compartment.SyncPush: false, compartment.SyncPR: false, compartment.SyncAutomerge: true,
	} {
		t.Run(string(mode), func(t *testing.T) {
			home, codeRoot := newHome(t)
			manifest := filepath.Join(home, ".claude-acme", "brain.toml")
			content, err := os.ReadFile(manifest)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(manifest, append(content, []byte("\nsync = \""+string(mode)+"\"\n")...), 0o600))
			// The pull request modes list the vault's session branches, so it has to be a repository.
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			vault := filepath.Join(home, "brains", "acme", "vault")
			require.NoError(t, exec.Command("git", "-C", vault, "init", "-q").Run())
			var out bytes.Buffer

			err = SessionStart(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &out)

			require.NoError(t, err)
			assert.Equal(t, asks, strings.Contains(out.String(), "**Ask before noting.**"))
		})
	}
}

func TestSessionStartReportsAVaultItCouldNotPull(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := filepath.Join(home, "brains", "acme", "vault")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", filepath.Join(home, "missing.git")}} {
		require.NoError(t, exec.Command("git", append([]string{"-C", vault}, args...)...).Run())
	}
	var out bytes.Buffer

	err := SessionStart(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &out)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "Brain vault could not be updated from its remote")
	assert.Contains(t, out.String(), "## Top of mind")
}

func TestFirstLines(t *testing.T) {
	tests := []struct {
		name    string
		content string
		n       int
		want    string
	}{
		{"stops after n lines", "one\ntwo\nthree\n", 2, "one\ntwo\n"},
		{"shorter file", "one\n", 5, "one\n"},
		{"no final newline", "one\ntwo", 5, "one\ntwo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "note.md")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

			got, err := firstLines(path, tt.n)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSessionStartListsTheInboxAndWhatWaitsInTheOutbox(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := filepath.Join(home, "brains", "acme", "vault")
	files := map[string]string{
		"inbox/.gitkeep":                "",
		"inbox/guidance-from-home.md":   "# Guidance\n",
		"outbox/.gitkeep":               "",
		"outbox/agents-for-home.md":     "---\nto: home\nstatus: ready\n---\n",
		"outbox/old-handoff-to-home.md": "---\nto: home\nstatus: sent\n---\n",
	}
	for path, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(vault, path)), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(vault, path), []byte(content), 0o600))
	}
	var out bytes.Buffer

	err := SessionStart(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &out)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "## Inbox: not filed yet\n\n- inbox/guidance-from-home.md\n")
	assert.Contains(t, out.String(), "## Outbox: waiting for the user\n\n- outbox/agents-for-home.md (to home, ready)\n")
	assert.NotContains(t, out.String(), "old-handoff-to-home")
}

func TestSessionStartWithEmptyMailFoldersPrintsNoMailSections(t *testing.T) {
	home, codeRoot := newHome(t)
	var out bytes.Buffer

	err := SessionStart(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &out)

	require.NoError(t, err)
	assert.NotContains(t, out.String(), "## Inbox")
	assert.NotContains(t, out.String(), "## Outbox")
}
