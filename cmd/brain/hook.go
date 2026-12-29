package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sissythem/brain-kit/internal/hook"
)

// hooks holds the Claude Code and Lumo Code hooks this binary implements, run as `brain hook <name>`.
var hooks = map[string]command{
	"bell-clear":      runBellClear,
	"bell-mark":       runBellMark,
	"compact-context": runCompactContext,
	"compact-mark":    runCompactMark,
	"session-end":     runSessionEnd,
	"session-start":   runSessionStart,
	"vault-claim":     runVaultClaim,
}

// runHook runs one hook. A hook never fails the session: its error is printed to stderr and the
// command still succeeds. Only an unknown hook name, which is a mistake in settings.json, fails.
func runHook(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: brain hook <name>")
	}
	run, ok := hooks[args[0]]
	if !ok {
		return fmt.Errorf("unknown hook '%s'", args[0])
	}
	if err := run(ctx, args[1:], stdout, stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "brain: hook %s: %v\n", args[0], err)
	}
	return nil
}

func runBellMark(ctx context.Context, _ []string, _, _ io.Writer) error {
	return hook.MarkWaiting(ctx, os.Getenv("TMUX") != "")
}

func runBellClear(ctx context.Context, _ []string, _, _ io.Writer) error {
	return hook.ClearWaiting(ctx, os.Getenv("TMUX") != "")
}

// runSessionStart prints the session's compartment context, reading Claude Code's input on stdin.
func runSessionStart(ctx context.Context, _ []string, stdout, _ io.Writer) error {
	env, err := hookEnv()
	if err != nil {
		return err
	}
	return hook.SessionStart(ctx, env, os.Stdin, stdout)
}

// runCompactMark is Lumo Code's pre_compact hook, and runCompactContext its user_prompt hook.
func runCompactMark(_ context.Context, _ []string, _, _ io.Writer) error {
	env, err := hookEnv()
	if err != nil {
		return err
	}
	dir, err := compactionMarkDir()
	if err != nil {
		return err
	}
	return hook.MarkCompaction(env, dir, os.Stdin)
}

func runCompactContext(ctx context.Context, _ []string, stdout, _ io.Writer) error {
	env, err := hookEnv()
	if err != nil {
		return err
	}
	dir, err := compactionMarkDir()
	if err != nil {
		return err
	}
	return hook.ContextAfterCompaction(ctx, env, dir, os.Stdin, stdout)
}

func compactionMarkDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "brain-kit", "compacted"), nil
}

// runSessionEnd commits and pushes, or proposes, the session's vault changes.
func runSessionEnd(ctx context.Context, _ []string, _, stderr io.Writer) error {
	env, err := hookEnv()
	if err != nil {
		return err
	}
	return hook.SessionEnd(ctx, env, os.Stdin, stderr)
}

// runVaultClaim records the vault files a tool call changes as the session's own, reading Claude
// Code's input on stdin.
func runVaultClaim(ctx context.Context, _ []string, _, _ io.Writer) error {
	env, err := hookEnv()
	if err != nil {
		return err
	}
	return hook.ClaimVaultWrites(ctx, env, os.Stdin)
}

// hookEnv reads what the session hooks need from the environment and the working directory.
func hookEnv() (hook.Env, error) {
	finder, err := finderFromEnvironment()
	if err != nil {
		return hook.Env{}, err
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return hook.Env{}, err
	}
	return hook.Env{Finder: finder, NewSearcher: searcherOrTextMatch, WorkingDir: workingDir}, nil
}
