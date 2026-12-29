package hook

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Claude Code runs the session-start hook again after a compaction. Lumo Code does not: it has a
// hook before one, whose output the agent never sees, and one for each prompt, whose output it
// does. So the first leaves a mark in markDir and the second prints the context when it finds one.

// MarkCompaction records that the session on stdin is being compacted.
func MarkCompaction(env Env, markDir string, stdin io.Reader) error {
	input := readStartInput(stdin, env.WorkingDir)
	if input.SessionID == "" {
		return nil
	}
	if err := os.MkdirAll(markDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(compactionMark(markDir, input.SessionID), nil, 0o600)
}

// ContextAfterCompaction prints the context for a compacted session, once per compaction.
func ContextAfterCompaction(ctx context.Context, env Env, markDir string, stdin io.Reader, out io.Writer) error {
	input := readStartInput(stdin, env.WorkingDir)
	if input.SessionID == "" {
		return nil
	}
	err := os.Remove(compactionMark(markDir, input.SessionID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	input.Source = "compact"
	return printStart(ctx, env, input, out)
}

func compactionMark(markDir, sessionID string) string {
	return filepath.Join(markDir, filepath.Base(sessionID))
}
