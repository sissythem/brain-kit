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

	branch := SessionBranchPrefix + "20261204-173005"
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
	require.NoError(t, v.RecordBeforeShell(ctx, "me"))
	write(t, vault, "sessions/mine.md", "written by the command\n")
	write(t, vault, "00-home/top-of-mind.md", "# Top of mind\n\n- theirs\n- mine\n")

	require.NoError(t, v.ClaimShellChanges(ctx, "me"))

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
