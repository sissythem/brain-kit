package vault

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func committedFiles(t *testing.T, vault, rev string) string {
	t.Helper()
	return run(t, vault, "show", "--format=", "--name-status", rev)
}

func TestSnapshotCommitsOnlyTheSessionsOwnFiles(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	mine := write(t, vault, "sessions/mine.md", "mine\n")
	write(t, vault, "sessions/theirs.md", "theirs\n")
	require.NoError(t, v.Claim(ctx, "me", mine))
	require.NoError(t, v.Claim(ctx, "them", "sessions/theirs.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "A\tsessions/mine.md\n", committedFiles(t, vault, "HEAD"))
	assert.Equal(t, "?? sessions/theirs.md\n", run(t, vault, "status", "--porcelain", "--untracked-files=all"),
		"the other session's file is left for its own end, and the index matches the new commit")
}

func TestProposeLeavesTheWorkingTreeAndOtherSessionsAlone(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	stubGH(t, false)
	v := New(vault).WithClock(fixedClock)
	ctx := context.Background()
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- mine\n")
	write(t, vault, "sessions/theirs.md", "theirs\n")
	require.NoError(t, v.Claim(ctx, "me", "00-home/top-of-mind.md"))
	require.NoError(t, v.Claim(ctx, "them", "sessions/theirs.md"))
	head := run(t, vault, "rev-parse", "HEAD")

	require.NoError(t, v.Propose(ctx, "me"))

	branch := SessionBranchPrefix + "20261204-173005-me"
	assert.Equal(t, "M\t00-home/top-of-mind.md\n", committedFiles(t, vault, branch))
	assert.Equal(t, head, run(t, vault, "rev-parse", "HEAD"), "main does not move")
	assert.Equal(t, " M 00-home/top-of-mind.md\n?? sessions/theirs.md\n",
		run(t, vault, "status", "--porcelain", "--untracked-files=all"), "nothing disappears from the working tree")
}

func TestUnclaimedChangesWaitWhileAnotherSessionIsLive(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	write(t, vault, "knowledge/edited-by-hand.md", "hand\n")
	require.NoError(t, v.Claim(ctx, "them", "sessions/theirs.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "1\n", run(t, vault, "rev-list", "--count", "HEAD"), "nothing committed")
}

func TestUnclaimedChangesAreCommittedWhenNoOtherSessionIsLive(t *testing.T) {
	vault := newVault(t)
	ctx := context.Background()
	write(t, vault, "knowledge/edited-by-hand.md", "hand\n")
	require.NoError(t, New(vault).Claim(ctx, "crashed", "sessions/old.md"))
	claims, err := New(vault).claimsFile(ctx, "crashed", "")
	require.NoError(t, err)
	old := time.Now().Add(-2 * liveClaimAge)
	require.NoError(t, os.Chtimes(claims, old, old))

	require.NoError(t, New(vault).Snapshot(ctx, "me"))

	assert.Equal(t, "A\tknowledge/edited-by-hand.md\n", committedFiles(t, vault, "HEAD"))
}

func TestAChangeWaitingInASessionBranchIsNotProposedAgain(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	calls := stubGH(t, false)
	ctx := context.Background()
	write(t, vault, "sessions/first.md", "first\n")
	require.NoError(t, New(vault).WithClock(fixedClock).Propose(ctx, "first"))
	require.NoError(t, New(vault).Release(ctx, "first"))
	later := New(vault).WithClock(func() time.Time { return fixedClock().Add(time.Hour) })

	require.NoError(t, later.Propose(ctx, "second"))

	pending, err := later.PendingProposals(ctx)
	require.NoError(t, err)
	assert.Len(t, pending, 1)
	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, 1, countLines(string(recorded)))
}

func TestAClaimedDeletionIsCommitted(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	require.NoError(t, os.Remove(filepath.Join(vault, "00-home/top-of-mind.md")))
	require.NoError(t, v.Claim(ctx, "me", "00-home/top-of-mind.md"))
	require.NoError(t, v.Claim(ctx, "them", "sessions/theirs.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "D\t00-home/top-of-mind.md\n", committedFiles(t, vault, "HEAD"))
	assert.Empty(t, run(t, vault, "status", "--porcelain"))
}

func TestShellChangesAreClaimedButEarlierOnesAreNot(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	write(t, vault, "sessions/theirs.md", "written before the command\n")
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- theirs\n")
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "tool-1"))
	write(t, vault, "sessions/mine.md", "written by the command\n")
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- theirs\n- mine\n")

	require.NoError(t, v.ClaimShellChanges(ctx, "me", "tool-1"))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	require.Len(t, claims, 1)
	assert.ElementsMatch(t, []string{"00-home/top-of-mind.md", "sessions/mine.md"}, claims[0].paths)
}

func TestClaimIgnoresPathsOutsideTheVault(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()

	require.NoError(t, v.Claim(ctx, "me",
		filepath.Join(t.TempDir(), "elsewhere.md"),
		filepath.Join(vault, ".git", "config"),
		filepath.Join(vault, "..", "sibling.md"),
	))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	assert.Empty(t, claims)
}

func TestClaimRefusesASessionIDThatLeavesTheClaimsFolder(t *testing.T) {
	vault := newVault(t)

	for _, id := range []string{"", "../escape", "a/b", ".hidden"} {
		assert.Error(t, New(vault).Claim(context.Background(), id, "sessions/x.md"), id)
	}
}

func countLines(s string) int {
	return len(nonEmptyLines(s))
}

func TestPullAfterTheProposalIsMergedBringsTheNoteInCleanly(t *testing.T) {
	vault := newVault(t)
	other := withRemote(t, vault)
	stubGH(t, false)
	ctx := context.Background()
	v := New(vault).WithClock(fixedClock)
	write(t, vault, "sessions/note.md", "note\n")
	require.NoError(t, v.Claim(ctx, "me", "sessions/note.md"))
	require.NoError(t, v.Propose(ctx, "me"))
	branch := SessionBranchPrefix + "20261204-173005-me"
	// The pull request is merged on the remote and its branch deleted.
	run(t, other, "fetch", "-q", "origin", branch)
	run(t, other, "merge", "-q", "--squash", "FETCH_HEAD")
	run(t, other, "commit", "-q", "-m", "merge")
	run(t, other, "push", "-q", "origin", "main", ":"+branch)

	require.NoError(t, v.Pull(ctx))

	assert.Equal(t, "note\n", run(t, vault, "show", "HEAD:sessions/note.md"))
	assert.Empty(t, run(t, vault, "status", "--porcelain"))
}

func TestPullKeepsALocalChangeTheUpstreamDoesNotHold(t *testing.T) {
	vault := newVault(t)
	other := withRemote(t, vault)
	write(t, other, "sessions/remote.md", "remote\n")
	run(t, other, "add", "-A")
	run(t, other, "commit", "-q", "-m", "remote")
	run(t, other, "push", "-q")
	write(t, vault, "sessions/remote.md", "different\n")

	err := New(vault).Pull(context.Background())

	require.Error(t, err, "git refuses to overwrite a different untracked file")
	assert.Equal(t, "different\n", readFile(t, filepath.Join(vault, "sessions/remote.md")), "and it is never deleted")
}

func TestAStaleClaimNoLongerHoldsItsFilesBack(t *testing.T) {
	vault := newVault(t)
	ctx := context.Background()
	write(t, vault, "sessions/crashed.md", "crashed\n")
	require.NoError(t, New(vault).Claim(ctx, "crashed", "sessions/crashed.md"))
	claims, err := New(vault).claimsFile(ctx, "crashed", "")
	require.NoError(t, err)
	old := time.Now().Add(-2 * liveClaimAge)
	require.NoError(t, os.Chtimes(claims, old, old))

	require.NoError(t, New(vault).Snapshot(ctx, "me"))

	assert.Equal(t, "A\tsessions/crashed.md\n", committedFiles(t, vault, "HEAD"))
}

func TestAProposalThatCannotBeSharedStillReleasesTheClaims(t *testing.T) {
	vault := newVault(t)
	stubGH(t, false) // no remote: the push fails
	ctx := context.Background()
	write(t, vault, "sessions/note.md", "note\n")
	v := New(vault)
	require.NoError(t, v.Claim(ctx, "me", "sessions/note.md"))

	err := v.Propose(ctx, "me")

	assert.ErrorContains(t, err, "not pushed")
	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	assert.Empty(t, claims, "the commit is on a branch, so the claims are done")
}

func TestShellCommandsRunningAtOnceAreBothClaimed(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "a"))
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "b"))
	write(t, vault, "sessions/a.md", "a\n")
	require.NoError(t, v.ClaimShellChanges(ctx, "me", "a"))
	write(t, vault, "sessions/b.md", "b\n")

	require.NoError(t, v.ClaimShellChanges(ctx, "me", "b"))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	require.Len(t, claims, 1)
	assert.ElementsMatch(t, []string{"sessions/a.md", "sessions/b.md"}, claims[0].paths)
}

func TestAShellCommandDoesNotClaimAFileAnotherSessionClaimedWhileItRan(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "long"))
	before, err := v.beforeFile(ctx, "me", "long")
	require.NoError(t, err)
	earlier := time.Now().Add(-time.Minute)
	require.NoError(t, os.Chtimes(before, earlier, earlier))
	theirs := write(t, vault, "sessions/theirs.md", "theirs\n")
	require.NoError(t, v.Claim(ctx, "them", theirs))

	require.NoError(t, v.ClaimShellChanges(ctx, "me", "long"))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	for _, c := range claims {
		if c.session == "me" {
			assert.NotContains(t, c.paths, "sessions/theirs.md")
		}
	}
}

func TestEditingAProposedNoteAddsToItsPullRequest(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	calls := stubGH(t, false)
	ctx := context.Background()
	write(t, vault, "sessions/note.md", "first\n")
	require.NoError(t, New(vault).Claim(ctx, "me", "sessions/note.md"))
	require.NoError(t, New(vault).WithClock(fixedClock).Propose(ctx, "me"))
	write(t, vault, "sessions/note.md", "first\nsecond\n")
	require.NoError(t, New(vault).Claim(ctx, "cleared", "sessions/note.md"))

	require.NoError(t, New(vault).WithClock(func() time.Time { return fixedClock().Add(time.Hour) }).Propose(ctx, "cleared"))

	branch := SessionBranchPrefix + "20261204-173005-me"
	pending, err := New(vault).PendingProposals(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{branch}, pending)
	assert.Equal(t, "first\nsecond\n", run(t, vault, "show", "origin/"+branch+":sessions/note.md"), "pushed to the open pull request")
	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, 1, countLines(string(recorded)), "no second pull request")
}

func TestAFileNamedLikeAPatternCommitsOnlyItself(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	write(t, vault, "sessions/n*.md", "star\n")
	write(t, vault, "sessions/n1.md", "theirs\n")
	require.NoError(t, v.Claim(ctx, "me", "sessions/n*.md"))
	require.NoError(t, v.Claim(ctx, "them", "sessions/n1.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "A\tsessions/n*.md\n", committedFiles(t, vault, "HEAD"))
}

func TestANestedRepositoryDoesNotStopTheVaultBeingCommitted(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	run(t, vault, "init", "-q", filepath.Join(vault, "clone"))
	note := write(t, vault, "sessions/mine.md", "mine\n")
	require.NoError(t, v.Claim(ctx, "me", note))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "A\tsessions/mine.md\n", committedFiles(t, vault, "HEAD"))
}

func TestAProposedSymlinkIsNotProposedAgain(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	calls := stubGH(t, false)
	ctx := context.Background()
	require.NoError(t, os.Symlink("../00-home/top-of-mind.md", filepath.Join(vault, "sessions-link.md")))
	require.NoError(t, New(vault).WithClock(fixedClock).Propose(ctx, "first"))

	require.NoError(t, New(vault).WithClock(func() time.Time { return fixedClock().Add(time.Hour) }).Propose(ctx, "second"))

	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, 1, countLines(string(recorded)))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestClaimIgnoresTheVaultFolderAndItsParent(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()

	require.NoError(t, v.Claim(ctx, "me", vault, filepath.Dir(vault), "."))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	assert.Empty(t, claims)
}

func TestFileNamesWithEdgeSpacesAndNewlinesAreCommitted(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	names := []string{"knowledge/trail ", "knowledge/new\nline.md", " lead.md"}
	for _, name := range names {
		write(t, vault, name, "x\n")
	}
	require.NoError(t, v.Claim(ctx, "me", names...))
	require.NoError(t, v.Claim(ctx, "them", "sessions/theirs.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	committed := run(t, vault, "show", "--format=", "--name-only", "-z", "HEAD")
	for _, name := range names {
		assert.Contains(t, committed, name+"\x00")
	}
}

func TestADeletionWaitingInASessionBranchIsNotProposedAgain(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	calls := stubGH(t, false)
	ctx := context.Background()
	require.NoError(t, os.Remove(filepath.Join(vault, "00-home/top-of-mind.md")))
	require.NoError(t, New(vault).WithClock(fixedClock).Propose(ctx, "first"))

	require.NoError(t, New(vault).WithClock(func() time.Time { return fixedClock().Add(time.Hour) }).Propose(ctx, "second"))

	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, 1, countLines(string(recorded)))
}

func TestAChangedVersionOfAProposedFileIsProposedAgain(t *testing.T) {
	vault := newVault(t)
	withRemote(t, vault)
	stubGH(t, false)
	ctx := context.Background()
	write(t, vault, "knowledge/hand.md", "first\n")
	require.NoError(t, New(vault).WithClock(fixedClock).Propose(ctx, "first"))
	write(t, vault, "knowledge/hand.md", "second\n")

	require.NoError(t, New(vault).WithClock(func() time.Time { return fixedClock().Add(time.Hour) }).Propose(ctx, "second"))

	branch := SessionBranchPrefix + "20261204-173005-first"
	assert.Equal(t, "second\n", run(t, vault, "show", branch+":knowledge/hand.md"), "added to the pending branch")
}

func TestASessionsOwnClaimsDoNotHoldBackUnclaimedChanges(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	mine := write(t, vault, "sessions/mine.md", "mine\n")
	write(t, vault, "knowledge/by-hand.md", "hand\n")
	require.NoError(t, v.Claim(ctx, "me", mine))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "A\tknowledge/by-hand.md\nA\tsessions/mine.md\n", committedFiles(t, vault, "HEAD"))
}

func TestAShellCommandThatRevertsAFileClaimsIt(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- draft\n")
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "t"))
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n")

	require.NoError(t, v.ClaimShellChanges(ctx, "me", "t"))

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	require.Len(t, claims, 1)
	assert.Equal(t, []string{"00-home/top-of-mind.md"}, claims[0].paths)
}

func TestShellRecordsAreRemovedAndNeverCountAsClaims(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	require.NoError(t, v.ClaimShellChanges(ctx, "me", "never-recorded"), "a missing record is not an error")
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "a"))
	require.NoError(t, v.RecordBeforeShell(ctx, "me", "b"))
	write(t, vault, "sessions/a.md", "a\n")
	require.NoError(t, v.ClaimShellChanges(ctx, "me", "a"))
	a, err := v.beforeFile(ctx, "me", "a")
	require.NoError(t, err)
	assert.NoFileExists(t, a, "a record is removed once used")

	claims, err := v.allClaims(ctx)
	require.NoError(t, err)
	require.Len(t, claims, 1, "the record left for b is not a session")

	require.NoError(t, v.Release(ctx, "me"))
	b, err := v.beforeFile(ctx, "me", "b")
	require.NoError(t, err)
	assert.NoFileExists(t, b, "released with the claims")
}

func TestSnapshotLeavesFilesSomeoneStagedStaged(t *testing.T) {
	vault := newVault(t)
	v := New(vault)
	ctx := context.Background()
	write(t, vault, "knowledge/staged.md", "staged\n")
	run(t, vault, "add", "knowledge/staged.md")
	mine := write(t, vault, "sessions/mine.md", "mine\n")
	require.NoError(t, v.Claim(ctx, "me", mine))
	require.NoError(t, v.Claim(ctx, "them", "knowledge/staged.md"))

	require.NoError(t, v.Snapshot(ctx, "me"))

	assert.Equal(t, "A  knowledge/staged.md\n", run(t, vault, "status", "--porcelain"))
}
