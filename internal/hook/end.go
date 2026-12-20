package hook

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/vault"
)

// SessionEnd keeps what the session wrote: it commits the files the session changed in the vault
// and pushes them, or proposes them as a pull request in a vault that syncs with pull requests,
// then refreshes the search index. Files another session changed stay for that session's end. Each
// step that fails writes a notice and the others still run, since the session is over and nothing
// can wait for an answer.
func SessionEnd(ctx context.Context, env Env, stdin io.Reader, notices io.Writer) error {
	input := readStartInput(stdin, env.WorkingDir)
	session, err := env.Finder.Session(input.Cwd)
	var guarded *compartment.GuardedError
	if errors.As(err, &guarded) || errors.Is(err, compartment.ErrNoCompartment) {
		return nil
	}
	if err != nil {
		return err
	}
	v := vault.New(session.Vault)
	if !v.Available() {
		return nil
	}
	var commitErr error
	if session.Sync == compartment.SyncPR {
		commitErr = v.Propose(ctx, input.SessionID)
		notify(notices, commitErr)
	} else {
		commitErr = v.Snapshot(ctx, input.SessionID)
		notify(notices, commitErr)
		notify(notices, v.Push(ctx))
	}
	if commitErr == nil && input.SessionID != "" {
		notify(notices, v.Release(ctx, input.SessionID))
	}
	notify(notices, env.NewSearcher(session.Manifest).Reindex(ctx))
	return nil
}

func notify(notices io.Writer, err error) {
	if err != nil {
		_, _ = fmt.Fprintf(notices, "brain: %v\n", err)
	}
}
