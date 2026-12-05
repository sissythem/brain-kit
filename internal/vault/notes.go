package vault

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ProposedNote is a session note on a session branch rather than in the working tree.
type ProposedNote struct {
	Branch string
	// Path is the note's path in the vault, such as sessions/2026/12/2026-12-04-retry.md.
	Path    string
	Content string
}

// LatestSessionNote returns the session note whose file name sorts last, which is the newest by
// the date the name starts with. Notes live in sessions/YYYY/MM/, or flat in older vaults, so the
// name decides, not the path. It returns false when there are no session notes.
func (v Vault) LatestSessionNote() (string, bool, error) {
	notes, err := v.sessionNotes()
	if err != nil || len(notes) == 0 {
		return "", false, err
	}
	sort.SliceStable(notes, func(i, j int) bool { return filepath.Base(notes[i]) < filepath.Base(notes[j]) })
	return notes[len(notes)-1], true, nil
}

// ChangedLastSessionNote returns the session note modified most recently, which is not always the
// one whose name sorts last. It returns false when there are no session notes.
func (v Vault) ChangedLastSessionNote() (string, bool, error) {
	notes, err := v.sessionNotes()
	if err != nil || len(notes) == 0 {
		return "", false, err
	}
	var newest string
	var newestTime time.Time
	for _, note := range notes {
		info, err := os.Stat(note)
		if err != nil {
			return "", false, err
		}
		if newest == "" || info.ModTime().After(newestTime) {
			newest, newestTime = note, info.ModTime()
		}
	}
	return newest, true, nil
}

// SessionNoteFor returns the session note whose frontmatter names the session, the last by path
// when several do. It returns false when the session has no note yet.
func (v Vault) SessionNoteFor(sessionID string) (string, bool, error) {
	if sessionID == "" {
		return "", false, nil
	}
	notes, err := v.sessionNotes()
	if err != nil {
		return "", false, err
	}
	sort.Strings(notes)
	want := "session_id: " + sessionID
	for i := len(notes) - 1; i >= 0; i-- {
		has, err := hasLine(notes[i], want)
		if err != nil {
			return "", false, err
		}
		if has {
			return notes[i], true, nil
		}
	}
	return "", false, nil
}

// NewestProposedNote returns the last session note on the session branch committed most
// recently, for a vault that syncs with pull requests: after /clear, the cleared session's note
// is on that branch, not in the working tree. It returns false when there is no such note.
func (v Vault) NewestProposedNote(ctx context.Context) (ProposedNote, bool, error) {
	out, err := v.git(ctx, "for-each-ref", "--sort=-committerdate", "--count=1", "--format=%(refname:short)", "refs/heads/"+SessionBranchPrefix+"*")
	branch := strings.TrimRight(out, "\n")
	if err != nil || branch == "" {
		return ProposedNote{}, false, err
	}
	changed, err := v.git(ctx, "diff-tree", "--no-commit-id", "--name-only", "-r", branch, "--", "sessions/")
	if err != nil {
		return ProposedNote{}, false, err
	}
	files := nonEmptyLines(changed)
	if len(files) == 0 {
		return ProposedNote{}, false, nil
	}
	notePath := files[len(files)-1]
	content, err := v.git(ctx, "show", branch+":"+notePath)
	if err != nil {
		return ProposedNote{}, false, err
	}
	return ProposedNote{Branch: branch, Path: notePath, Content: content}, true, nil
}

// sessionNotes returns every markdown file under sessions/, in no particular order.
func (v Vault) sessionNotes() ([]string, error) {
	var notes []string
	err := filepath.WalkDir(filepath.Join(v.dir, "sessions"), func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && filepath.Ext(p) == ".md" {
			notes = append(notes, p)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return notes, err
}

// hasLine reports whether a file has a line exactly equal to want.
func hasLine(file, want string) (bool, error) {
	f, err := os.Open(file)
	if err != nil {
		return false, err
	}
	// Opened only for reading, so an error from Close loses nothing.
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if scanner.Text() == want {
			return true, nil
		}
	}
	return false, scanner.Err()
}
