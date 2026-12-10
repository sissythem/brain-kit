package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sissythem/brain-kit/internal/frontmatter"
)

// The folders through which material moves between a compartment and the outside: other
// compartments, and anything posted or sent on the user's behalf.
const (
	inboxDir  = "inbox"
	outboxDir = "outbox"
)

// The outbox statuses after which an item no longer waits for anyone.
const (
	StatusSent    = "sent"
	StatusDropped = "dropped"
)

// OutboxItem is one item waiting in the outbox: a draft for another compartment or for the
// outside, which leaves only once the user says so.
type OutboxItem struct {
	// Name is the item's file name in outbox/, or its folder's name with a trailing slash.
	Name string
	// To is where it is going, from the `to:` frontmatter.
	To string
	// Status is draft, ready, sent or dropped, from the `status:` frontmatter; empty when missing.
	Status string
}

// InboxItems returns what is waiting in inbox/ to be filed: each file or folder at its top, by
// name, with a trailing slash on folders. Hidden entries such as .gitkeep are left out, and a
// vault without an inbox has nothing waiting.
func (v Vault) InboxItems() ([]string, error) {
	entries, err := v.visibleEntries(inboxDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, displayName(entry))
	}
	return names, nil
}

// OutboxItems returns the items in outbox/ that still wait: every one whose status is not sent
// or dropped, by name. An item is a markdown file, or a folder whose README.md carries the
// frontmatter. Hidden entries are left out, and a vault without an outbox has nothing waiting.
func (v Vault) OutboxItems() ([]OutboxItem, error) {
	entries, err := v.visibleEntries(outboxDir)
	if err != nil {
		return nil, err
	}
	var waiting []OutboxItem
	for _, entry := range entries {
		item, err := v.outboxItem(entry)
		if err != nil {
			return nil, err
		}
		if item.Status == StatusSent || item.Status == StatusDropped {
			continue
		}
		waiting = append(waiting, item)
	}
	return waiting, nil
}

// outboxItem reads one outbox entry's frontmatter.
func (v Vault) outboxItem(entry fs.DirEntry) (OutboxItem, error) {
	manifest := filepath.Join(v.dir, outboxDir, entry.Name())
	if entry.IsDir() {
		manifest = filepath.Join(manifest, "README.md")
	}
	item := OutboxItem{Name: displayName(entry)}
	if _, err := os.Stat(manifest); errors.Is(err, fs.ErrNotExist) {
		return item, nil
	}
	var err error
	if item.To, err = frontmatter.Value(manifest, "to"); err != nil {
		return item, err
	}
	item.Status, err = frontmatter.Value(manifest, "status")
	return item, err
}

// visibleEntries lists a top-level vault folder without its hidden entries, sorted by name. A
// missing folder has no entries.
func (v Vault) visibleEntries(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(filepath.Join(v.dir, dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	visible := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			visible = append(visible, entry)
		}
	}
	sort.Slice(visible, func(i, j int) bool { return visible[i].Name() < visible[j].Name() })
	return visible, nil
}

func displayName(entry fs.DirEntry) string {
	if entry.IsDir() {
		return entry.Name() + "/"
	}
	return entry.Name()
}
