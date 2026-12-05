package provision

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteEnvrcSelectsTheProfileRelativeToHome(t *testing.T) {
	home := t.TempDir()
	codeRoot := filepath.Join(home, "code", "acme")
	require.NoError(t, os.MkdirAll(codeRoot, 0o755))
	t.Setenv("PATH", t.TempDir()) // no direnv

	err := WriteEnvrc(codeRoot, filepath.Join(home, ".claude-acme"), home, &bytes.Buffer{})

	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(codeRoot, ".envrc"))
	require.NoError(t, err)
	assert.Equal(t, `# managed by brain-kit
export CLAUDE_CONFIG_DIR="$HOME/.claude-acme"
# Per-compartment identity and tokens (git author, SSH key, gh or glab config), if any.
if [[ -f "$HOME/.claude-acme/compartment.env" ]]; then
  source "$HOME/.claude-acme/compartment.env"
fi
`, string(content))
}

func TestWriteEnvrcWithAConfigDirOutsideHomeWritesItInFull(t *testing.T) {
	codeRoot := t.TempDir()
	t.Setenv("PATH", t.TempDir())

	require.NoError(t, WriteEnvrc(codeRoot, "/srv/claude-acme", "/home/you", &bytes.Buffer{}))

	content, err := os.ReadFile(filepath.Join(codeRoot, ".envrc"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `export CLAUDE_CONFIG_DIR="/srv/claude-acme"`)
}

func TestWriteEnvrcLeavesTheUsersOwnEnvrcAlone(t *testing.T) {
	codeRoot := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(codeRoot, ".envrc"), []byte("use nix\n"), 0o644))
	var warnings bytes.Buffer

	require.NoError(t, WriteEnvrc(codeRoot, "/home/you/.claude-acme", "/home/you", &warnings))

	content, err := os.ReadFile(filepath.Join(codeRoot, ".envrc"))
	require.NoError(t, err)
	assert.Equal(t, "use nix\n", string(content))
	assert.Contains(t, warnings.String(), "exists and is not ours, left untouched")
}

func TestWriteEnvrcForAMissingCodeRootWarns(t *testing.T) {
	var warnings bytes.Buffer

	require.NoError(t, WriteEnvrc(filepath.Join(t.TempDir(), "missing"), "/home/you/.claude-acme", "/home/you", &warnings))

	assert.Contains(t, warnings.String(), "does not exist, no .envrc written")
}

func TestWriteEnvrcAllowsItInDirenv(t *testing.T) {
	codeRoot, bin := t.TempDir(), t.TempDir()
	calls := filepath.Join(bin, "calls")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "direnv"), []byte("#!/bin/sh\necho \"$*\" >>"+calls+"\n"), 0o700))
	t.Setenv("PATH", bin)

	require.NoError(t, WriteEnvrc(codeRoot, "/home/you/.claude-acme", "/home/you", &bytes.Buffer{}))

	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, "allow "+codeRoot+"\n", string(recorded))
}
