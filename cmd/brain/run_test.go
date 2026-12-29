package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/worker"
)

func TestLaunchEnvSetsTheConfigDirOnce(t *testing.T) {
	manifest := compartment.Manifest{ConfigDir: "/home/you/.claude-acme"}

	env := launchEnv(manifest, []string{"HOME=/home/you", "CLAUDE_CONFIG_DIR=/home/you/.claude-other"})

	assert.Equal(t, []string{"HOME=/home/you", "CLAUDE_CONFIG_DIR=/home/you/.claude-acme"}, env)
}

// The script must pass Claude's arguments through unchanged, including ones with spaces, and load
// the env file only when it exists. It is run here with `printf` standing in for claude.
func TestLaunchScriptLoadsTheEnvFileAndPassesArgumentsThrough(t *testing.T) {
	dir := t.TempDir()
	writeExecutable(t, dir, "claude", "#!/bin/sh\nprintf '%s|' \"$MARK\" \"$@\"\n")
	writeExecutable(t, dir, "compartment.env", "export MARK=acme\n")
	manifest := compartment.Manifest{ConfigDir: dir}
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	out, err := exec.Command("bash", launchArgs(worker.AgentClaude, manifest, []string{"--name", "two words"})[1:]...).Output()

	require.NoError(t, err)
	assert.Equal(t, "acme|--name|two words|", string(out))
}

func TestLaunchScriptWithoutAnEnvFileStillStartsTheAgent(t *testing.T) {
	dir := t.TempDir()
	writeExecutable(t, dir, "lumo", "#!/bin/sh\nprintf 'started'\n")
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	out, err := exec.Command("bash", launchArgs(worker.AgentLumo, compartment.Manifest{ConfigDir: dir}, nil)[1:]...).Output()

	require.NoError(t, err)
	assert.Equal(t, "started", string(out))
}

func TestRunRunWithAnUnknownCompartmentFails(t *testing.T) {
	useHome(t)

	err := run(context.Background(), []string{"run", "nobody"}, &bytes.Buffer{}, &bytes.Buffer{})

	assert.EqualError(t, err, "no compartment named 'nobody'")
}

func writeExecutable(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700))
}
