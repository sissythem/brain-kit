package worker

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// startedLayout is how a record holds the time a worker started, in local time.
const startedLayout = "2006-01-02T15:04:05"

// record is what brain-kit keeps about one worker between commands, in
// <config dir>/workers/<slug>.env, as KEY="value" lines. The worker's state is not in it: that is
// read from tmux each time.
type record struct {
	Slug      string
	Dir       string
	Worktree  bool
	SessionID string
	Started   time.Time
}

// recordTemplate is a record file, key for key.
const recordTemplate = `WORKER_SLUG="%s"
WORKER_DIR="%s"
WORKER_WORKTREE="%s"
WORKER_SESSION_ID="%s"
WORKER_STARTED="%s"
`

// errNoRecord means a worker has no record, so it is not a worker of this compartment.
var errNoRecord = errors.New("no worker record")

func (w Workers) recordsDir() string {
	return filepath.Join(w.cfg.Compartment.ConfigDir, "workers")
}

func (w Workers) recordPath(slug string) string {
	return filepath.Join(w.recordsDir(), slug+".env")
}

// slugs returns the slug of every recorded worker, sorted.
func (w Workers) slugs() ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(w.recordsDir(), "*.env"))
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			slugs = append(slugs, strings.TrimSuffix(filepath.Base(path), ".env"))
		}
	}
	return slugs, nil
}

// readRecord reads a worker's record without running it as shell. It returns errNoRecord when the
// worker has none.
func (w Workers) readRecord(slug string) (record, error) {
	values, err := readAssignments(w.recordPath(slug))
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, errNoRecord
	}
	if err != nil {
		return record{}, err
	}
	rec, err := recordFrom(values)
	if err != nil {
		return record{}, fmt.Errorf("%s: %w", w.recordPath(slug), err)
	}
	return rec, nil
}

// recordFrom turns a record's assignments into a record. A key brain-kit never writes is an
// error, so a damaged record is reported rather than half read.
func recordFrom(values map[string]string) (record, error) {
	var rec record
	var err error
	for key, value := range values {
		switch key {
		case "WORKER_SLUG":
			rec.Slug = value
		case "WORKER_DIR":
			rec.Dir = value
		case "WORKER_WORKTREE":
			rec.Worktree, err = parseWorktree(value)
		case "WORKER_SESSION_ID":
			rec.SessionID = value
		case "WORKER_STARTED":
			rec.Started, err = time.ParseInLocation(startedLayout, value, time.Local)
		default:
			err = fmt.Errorf("unknown setting %s", key)
		}
		if err != nil {
			return record{}, err
		}
	}
	if rec.Dir == "" || rec.SessionID == "" {
		return record{}, errors.New("WORKER_DIR and WORKER_SESSION_ID are required")
	}
	return rec, nil
}

// parseWorktree reads the two values a record holds for WORKER_WORKTREE.
func parseWorktree(value string) (bool, error) {
	switch value {
	case "yes":
		return true, nil
	case "no":
		return false, nil
	}
	return false, fmt.Errorf("WORKER_WORKTREE must be yes or no: '%s'", value)
}

// writeRecord writes rec, replacing any record of the same worker.
func (w Workers) writeRecord(rec record) error {
	if err := os.MkdirAll(w.recordsDir(), 0o700); err != nil {
		return err
	}
	worktree := "no"
	if rec.Worktree {
		worktree = "yes"
	}
	content := fmt.Sprintf(recordTemplate, rec.Slug, rec.Dir, worktree, rec.SessionID, rec.Started.Format(startedLayout))
	return os.WriteFile(w.recordPath(rec.Slug), []byte(content), 0o600)
}

// newSessionID returns a random (version 4) UUID, which Claude accepts as a session id.
func newSessionID() string {
	b := make([]byte, 16)
	// crypto/rand.Read never returns an error: it crashes the program if the system's random
	// source fails.
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
