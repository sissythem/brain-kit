package vault

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolateGit keeps the user's git configuration (signing, hooks, default branch) out of the
// tests, and gives commits an author.
func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "t")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "t@example.org")
	}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return string(out)
}

func write(t *testing.T, dir, relative, content string) string {
	t.Helper()
	path := filepath.Join(dir, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// newVault creates a vault repository with one commit.
func newVault(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "00-home/top-of-mind.md", "# Top of mind\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "create vault")
	return dir
}

// withRemote gives the vault a bare repository as its remote, and returns a second clone of it
// standing in for another machine.
func withRemote(t *testing.T, vault string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	run(t, vault, "init", "-q", "--bare", "-b", "main", remote)
	run(t, vault, "remote", "add", "origin", remote)
	run(t, vault, "push", "-q", "-u", "origin", "main")
	other := filepath.Join(t.TempDir(), "other")
	run(t, vault, "clone", "-q", remote, other)
	return other
}

func TestAvailable(t *testing.T) {
	vault := newVault(t)

	assert.True(t, New(vault).Available())
	assert.False(t, New(t.TempDir()).Available())
}

func TestPullWithoutRemoteDoesNothing(t *testing.T) {
	vault := newVault(t)

	assert.NoError(t, New(vault).Pull(context.Background()))
}

func TestPullBringsInRemoteChangesAndKeepsLocalOnes(t *testing.T) {
	vault := newVault(t)
	other := withRemote(t, vault)
	write(t, other, "knowledge/ledger.md", "from the other machine\n")
	run(t, other, "add", "-A")
	run(t, other, "commit", "-q", "-m", "note")
	run(t, other, "push", "-q")
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- [ ] not committed yet\n")

	err := New(vault).Pull(context.Background())

	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(vault, "knowledge/ledger.md"))
	content, err := os.ReadFile(filepath.Join(vault, "00-home/top-of-mind.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "not committed yet")
}

func TestPullInAFolderThatIsNotARepositoryDoesNothing(t *testing.T) {
	isolateGit(t)

	assert.NoError(t, New(t.TempDir()).Pull(context.Background()))
}

func TestPullFromAnUnreachableRemoteFails(t *testing.T) {
	vault := newVault(t)
	run(t, vault, "remote", "add", "origin", filepath.Join(t.TempDir(), "missing.git"))

	err := New(vault).Pull(context.Background())

	assert.ErrorContains(t, err, "git fetch")
}

func TestPullThatConflictsLeavesTheVaultAsItWas(t *testing.T) {
	vault := newVault(t)
	other := withRemote(t, vault)
	write(t, other, "00-home/top-of-mind.md", "# Top of mind\n\n- from the other machine\n")
	run(t, other, "commit", "-q", "-am", "other")
	run(t, other, "push", "-q")
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- from this machine\n")
	run(t, vault, "commit", "-q", "-am", "local")
	before := run(t, vault, "rev-parse", "HEAD")

	err := New(vault).Pull(context.Background())

	require.Error(t, err)
	assert.Equal(t, before, run(t, vault, "rev-parse", "HEAD"))
	assert.NoDirExists(t, filepath.Join(vault, ".git", "rebase-merge"))
	assert.NoDirExists(t, filepath.Join(vault, ".git", "rebase-apply"))
}

func TestPendingProposalsListsUnmergedSessionBranches(t *testing.T) {
	vault := newVault(t)
	run(t, vault, "branch", SessionBranchPrefix+"20261201-120000")
	run(t, vault, "branch", "experiment")

	pending, err := New(vault).PendingProposals(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{SessionBranchPrefix + "20261201-120000"}, pending)
}

func TestDeleteMergedProposalsDeletesBranchesWhoseRemoteIsGone(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	merged, open := SessionBranchPrefix+"20261201-120000", SessionBranchPrefix+"20261202-120000"
	for _, branch := range []string{merged, open} {
		run(t, vault, "branch", branch)
		run(t, vault, "push", "-q", "-u", "origin", branch)
	}
	run(t, vault, "push", "-q", "origin", "--delete", merged)
	run(t, vault, "fetch", "-q", "--prune")
	v := New(vault)

	err := v.DeleteMergedProposals(context.Background())

	require.NoError(t, err)
	pending, err := v.PendingProposals(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{open}, pending)
	assert.NotContains(t, run(t, vault, "branch"), merged)
}

func TestLatestSessionNoteGoesByFileName(t *testing.T) {
	vault := newVault(t)
	write(t, vault, "sessions/2026-11-30-flat-older-layout.md", "")
	latest := write(t, vault, "sessions/2026/12/2026-12-04-retry.md", "")
	write(t, vault, "sessions/2026/12/2026-12-03-ledger.md", "")

	note, found, err := New(vault).LatestSessionNote()

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, latest, note)
}

func TestChangedLastSessionNoteGoesByModificationTime(t *testing.T) {
	vault := newVault(t)
	byName := write(t, vault, "sessions/2026/12/2026-12-04-retry.md", "")
	changedLast := write(t, vault, "sessions/2026/12/2026-12-03-ledger.md", "")
	require.NoError(t, os.Chtimes(byName, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)))

	note, found, err := New(vault).ChangedLastSessionNote()

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, changedLast, note)
}

func TestSessionNoteForFindsTheNoteNamingTheSession(t *testing.T) {
	vault := newVault(t)
	own := write(t, vault, "sessions/2026/12/2026-12-03-ledger.md", "---\nsession_id: s-1\n---\n")
	write(t, vault, "sessions/2026/12/2026-12-04-retry.md", "---\nsession_id: s-2\n---\n")
	write(t, vault, "sessions/2026/12/2026-12-05-mention.md", "it mentions session_id: s-1 inline\n")

	note, found, err := New(vault).SessionNoteFor("s-1")

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, own, note)
}

func TestSessionNoteLookupsWithoutNotesFindNothing(t *testing.T) {
	v := New(newVault(t))

	_, latestFound, err := v.LatestSessionNote()
	require.NoError(t, err)
	_, changedFound, err := v.ChangedLastSessionNote()
	require.NoError(t, err)
	_, ownFound, err := v.SessionNoteFor("s-1")
	require.NoError(t, err)

	assert.False(t, latestFound || changedFound || ownFound)
}

func TestNewestProposedNoteReadsTheNoteFromItsBranch(t *testing.T) {
	vault := newVault(t)
	branch := SessionBranchPrefix + "20261204-170000"
	run(t, vault, "switch", "-q", "-c", branch)
	write(t, vault, "sessions/2026/12/2026-12-04-cleared.md", "# cleared work\n")
	run(t, vault, "add", "-A")
	run(t, vault, "commit", "-q", "-m", "session notes")
	run(t, vault, "switch", "-q", "main")

	note, found, err := New(vault).NewestProposedNote(context.Background())

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, ProposedNote{Branch: branch, Path: "sessions/2026/12/2026-12-04-cleared.md", Content: "# cleared work\n"}, note)
	assert.NoFileExists(t, filepath.Join(vault, "sessions/2026/12/2026-12-04-cleared.md"))
}

func TestNewestProposedNoteWithoutSessionBranchesFindsNothing(t *testing.T) {
	_, found, err := New(newVault(t)).NewestProposedNote(context.Background())

	require.NoError(t, err)
	assert.False(t, found)
}
