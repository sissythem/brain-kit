package worker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindAgentPrefersClaudeAndFallsBackToLumo(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	_, err := FindAgent()
	require.ErrorContains(t, err, "neither claude nor lumo")

	for _, want := range []Agent{AgentLumo, AgentClaude} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, string(want)), []byte("#!/bin/sh\n"), 0o700))
		agent, err := FindAgent()
		require.NoError(t, err)
		assert.Equal(t, want, agent)
	}
}

func TestLumoResumesTheSessionItStarted(t *testing.T) {
	rec := record{Slug: "parser", SessionID: "0a1b2c3d-1111-4222-8333-444455556666", Worktree: true}

	assert.Equal(t, []string{"--name", "parser-0a1b2c3d", "do it"}, AgentLumo.startArgs(rec, "do it"))
	assert.Equal(t, []string{"--resume", "parser-0a1b2c3d"}, AgentLumo.resumeArgs(rec))
}

func TestAddWorktreeCreatesItNextToTheRepository(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo := filepath.Join(t.TempDir(), "app")
	require.NoError(t, exec.Command("git", "init", "-q", repo).Run())
	commit := exec.Command("git", "-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.org",
		"commit", "-q", "--allow-empty", "-m", "first")
	require.NoError(t, commit.Run())

	path, err := addWorktree(context.Background(), repo, "parser")

	require.NoError(t, err)
	assert.Equal(t, "app-parser", filepath.Base(path))
	assert.FileExists(t, filepath.Join(path, ".git"))

	again, err := addWorktree(context.Background(), repo, "parser")
	require.NoError(t, err, "the worktree is still there")
	assert.Equal(t, path, again)

	require.NoError(t, os.RemoveAll(path))
	again, err = addWorktree(context.Background(), repo, "parser")
	require.NoError(t, err, "only the branch is left")
	assert.Equal(t, path, again)
	assert.FileExists(t, filepath.Join(path, ".git"))
}
