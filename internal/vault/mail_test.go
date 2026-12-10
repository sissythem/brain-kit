package vault

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInboxItemsListsFilesAndFoldersWithoutHiddenOnes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "inbox/.gitkeep", "")
	write(t, dir, "inbox/guidance-from-sidequest/testing.md", "# Testing\n")
	write(t, dir, "inbox/2026-12-10-agents.md", "# Agents\n")

	items, err := New(dir).InboxItems()

	require.NoError(t, err)
	assert.Equal(t, []string{"2026-12-10-agents.md", "guidance-from-sidequest/"}, items)
}

func TestInboxItemsWithoutAnInboxIsEmpty(t *testing.T) {
	items, err := New(t.TempDir()).InboxItems()

	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestOutboxItemsLeavesOutSentAndDroppedOnes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "outbox/.gitkeep", "")
	write(t, dir, "outbox/a-draft.md", "---\nto: home\nstatus: draft\n---\n# Draft\n")
	write(t, dir, "outbox/b-sent.md", "---\nto: home\nstatus: sent\n---\n# Sent\n")
	write(t, dir, "outbox/c-dropped.md", "---\nto: home\nstatus: dropped\n---\n# Dropped\n")
	write(t, dir, "outbox/d-notes/README.md", "---\nto: sidequest\nstatus: ready\n---\n# Notes\n")
	write(t, dir, "outbox/e-bare.md", "# No frontmatter\n")

	items, err := New(dir).OutboxItems()

	require.NoError(t, err)
	assert.Equal(t, []OutboxItem{
		{Name: "a-draft.md", To: "home", Status: "draft"},
		{Name: "d-notes/", To: "sidequest", Status: "ready"},
		{Name: "e-bare.md"},
	}, items)
}

func TestOutboxItemsWithAFolderWithoutReadmeStillListsIt(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "outbox/notes/one.md", "# One\n")

	items, err := New(dir).OutboxItems()

	require.NoError(t, err)
	assert.Equal(t, []OutboxItem{{Name: "notes/"}}, items)
}
