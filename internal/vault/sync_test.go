package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixedClock is the time every dated name in these tests uses.
func fixedClock() time.Time {
	return time.Date(2026, 12, 4, 17, 30, 5, 0, time.Local)
}

// stubGH puts a gh on PATH that records its arguments, and returns the file it records to. With
// fail set, it exits 1 as gh does when it cannot open the pull request.
func stubGH(t *testing.T, fail bool) string {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >>" + calls + "\n"
	if fail {
		script += "exit 1\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

// withoutGH leaves only git on PATH, through a link in a folder of its own, so gh cannot be found
// even where it is installed next to git.
func withoutGH(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Symlink(lookGit(t), filepath.Join(dir, "git")))
	t.Setenv("PATH", dir)
}

func lookGit(t *testing.T) string {
	t.Helper()
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if info, err := os.Stat(filepath.Join(dir, "git")); err == nil && !info.IsDir() {
			return filepath.Join(dir, "git")
		}
	}
	t.Fatal("git not found on PATH")
	return ""
}

func TestSnapshotCommitsChangesWithTheDate(t *testing.T) {
	vault := newVault(t)
	write(t, vault, "knowledge/retry.md", "note\n")

	err := New(vault).WithClock(fixedClock).Snapshot(context.Background(), "s1")

	require.NoError(t, err)
	assert.Empty(t, run(t, vault, "status", "--porcelain"))
	assert.Equal(t, "chore: session snapshot 2026-12-04 17:30\n", run(t, vault, "log", "-1", "--format=%s"))
}

func TestSnapshotWithoutChangesCommitsNothing(t *testing.T) {
	vault := newVault(t)
	before := run(t, vault, "rev-parse", "HEAD")

	err := New(vault).Snapshot(context.Background(), "s1")

	require.NoError(t, err)
	assert.Equal(t, before, run(t, vault, "rev-parse", "HEAD"))
}

func TestPushSendsCommitsToTheRemote(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	write(t, vault, "knowledge/retry.md", "note\n")
	v := New(vault)
	require.NoError(t, v.Snapshot(context.Background(), "s1"))

	err := v.Push(context.Background())

	require.NoError(t, err)
	assert.Equal(t, run(t, vault, "rev-parse", "HEAD"), run(t, vault, "rev-parse", "origin/main"))
}

func TestPushWithoutRemoteDoesNothing(t *testing.T) {
	assert.NoError(t, New(newVault(t)).Push(context.Background()))
}

func TestPushToAnUnreachableRemoteSaysTheNextSessionRetries(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	run(t, vault, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))

	err := New(vault).Push(context.Background())

	assert.ErrorContains(t, err, "the next session end retries")
}

func TestProposeCommitsOnASessionBranchAndOpensAPullRequest(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	calls := stubGH(t, false)
	write(t, vault, "knowledge/retry.md", "proposed\n")
	branch := SessionBranchPrefix + "20261204-173005-s1"

	_, err := New(vault).WithClock(fixedClock).Propose(context.Background(), "s1")

	require.NoError(t, err)
	assert.Equal(t, "main\n", run(t, vault, "symbolic-ref", "--short", "HEAD"))
	assert.Equal(t, "docs: session notes 2026-12-04 17:30\n", run(t, vault, "log", "-1", "--format=%s", branch))
	assert.Contains(t, run(t, vault, "ls-remote", "origin"), "refs/heads/"+branch)
	assert.FileExists(t, filepath.Join(vault, "knowledge/retry.md"), "the working tree is left alone")
	assert.Equal(t, "proposed\n", run(t, vault, "show", branch+":knowledge/retry.md"))
	assert.Equal(t, run(t, vault, "rev-parse", "main~0"), run(t, vault, "rev-parse", "HEAD"), "main does not move")
	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, "pr create --base main --head "+branch+" --fill\n", string(recorded))
}

func TestProposeWithoutChangesCreatesNoBranch(t *testing.T) {
	vault := newVault(t)
	calls := stubGH(t, false)

	_, err := New(vault).Propose(context.Background(), "s1")

	require.NoError(t, err)
	pending, err := New(vault).PendingProposals(context.Background())
	require.NoError(t, err)
	assert.Empty(t, pending)
	assert.NoFileExists(t, calls)
}

func TestProposeKeepsTheCommitWhenItCannotShareIt(t *testing.T) {
	tests := []struct {
		name    string
		setUp   func(t *testing.T, vault string)
		wantErr string
	}{
		{"no remote", func(t *testing.T, _ string) { stubGH(t, false) }, "not pushed (no remote)"},
		{"unreachable remote", func(t *testing.T, vault string) {
			stubGH(t, false)
			run(t, vault, "remote", "add", "origin", filepath.Join(t.TempDir(), "missing.git"))
		}, "not pushed (offline?)"},
		{"gh missing", func(t *testing.T, vault string) { withRemote(t, vault); withoutGH(t) }, "gh not found"},
		{"gh fails", func(t *testing.T, vault string) { withRemote(t, vault); stubGH(t, true) }, "could not open a pull request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vault := newVault(t)
			tt.setUp(t, vault)
			write(t, vault, "knowledge/retry.md", "proposed\n")

			_, err := New(vault).WithClock(fixedClock).Propose(context.Background(), "s1")

			assert.ErrorContains(t, err, tt.wantErr)
			assert.Equal(t, "main\n", run(t, vault, "symbolic-ref", "--short", "HEAD"))
			assert.True(t, strings.Contains(run(t, vault, "branch"), SessionBranchPrefix+"20261204-173005-s1"))
		})
	}
}

// stubMergingGH puts a gh on PATH that does what `pr merge <branch>` does when main has not moved:
// it moves the remote's main to the branch and deletes the remote branch.
func stubMergingGH(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"[ \"$2\" = merge ] || exit 0\n" +
		"git push -q origin \"$3:main\" && git push -q origin --delete \"$3\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestProposeAndMergeLeavesTheVaultCleanAndUpToDate(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	stubMergingGH(t)
	write(t, vault, "knowledge/retry.md", "merged\n")

	err := New(vault).WithClock(fixedClock).ProposeAndMerge(context.Background(), "s1")

	require.NoError(t, err)
	assert.Empty(t, run(t, vault, "status", "--porcelain"))
	assert.Equal(t, "merged\n", run(t, vault, "show", "HEAD:knowledge/retry.md"))
	assert.Equal(t, run(t, vault, "rev-parse", "origin/main"), run(t, vault, "rev-parse", "HEAD"))
	assert.Empty(t, run(t, vault, "branch", "--list", SessionBranchPrefix+"*"))
}

func TestProposeAndMergeKeepsTheBranchWhenTheMergeFails(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$2\" = merge ] && { echo conflict; exit 1; }\nexit 0\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	write(t, vault, "knowledge/retry.md", "kept\n")

	err := New(vault).WithClock(fixedClock).ProposeAndMerge(context.Background(), "s1")

	assert.ErrorContains(t, err, "merge it by hand")
	assert.ErrorContains(t, err, "conflict")
	assert.FileExists(t, filepath.Join(vault, "knowledge/retry.md"))
	assert.NotEmpty(t, run(t, vault, "branch", "--list", SessionBranchPrefix+"*"))
}
