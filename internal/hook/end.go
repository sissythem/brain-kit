package hook

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/vault"
)

// SessionEnd keeps what the session wrote: it commits the vault and pushes it, or proposes it as
// a pull request in a vault that syncs with pull requests, then refreshes the search index. Each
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
	if session.Sync == compartment.SyncPR {
		notify(notices, v.Propose(ctx))
	} else {
		notify(notices, v.Snapshot(ctx))
		notify(notices, v.Push(ctx))
	}
	notify(notices, env.NewSearcher(session.Manifest).Reindex(ctx))
	return nil
}

func notify(notices io.Writer, err error) {
	if err != nil {
		_, _ = fmt.Fprintf(notices, "brain: %v\n", err)
	}
}
