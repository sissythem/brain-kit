package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sissythem/brain-kit/internal/hook"
	"github.com/sissythem/brain-kit/internal/worker"
)

const workerUsage = "usage: brain worker start <slug> [--dir D] [--worktree] | list | peek <slug> [lines] | attach <slug> | send <slug> <message> | stop <slug> | revive [--dry-run]"

// defaultPeekLines is how many lines `brain worker peek` shows when no number is given.
const defaultPeekLines = 30

// workerAction runs one `brain worker` action with the arguments after its name.
type workerAction func(ctx context.Context, workers worker.Workers, args []string, stdout, stderr io.Writer) error

// workerActions holds the worker actions this binary implements.
var workerActions = map[string]workerAction{
	"start":  runWorkerStart,
	"list":   runWorkerList,
	"peek":   runWorkerPeek,
	"attach": runWorkerAttach,
	"send":   runWorkerSend,
	"stop":   runWorkerStop,
	"revive": runWorkerRevive,
}

// runWorker runs a worker action for the session's compartment. The compartment is found before
// the action is read, so outside one every action says so the same way.
func runWorker(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	session, err := activeSession()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return errors.New(workerUsage)
	}
	action, ok := workerActions[args[0]]
	if !ok {
		return errors.New(workerUsage)
	}
	// Workers start through this binary's own `run`, so they get the same version of brain-kit
	// that started them, wherever it is installed.
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding the brain binary: %w", err)
	}
	// Without an agent, listing and stopping workers still work; only starting one fails, in `run`.
	agent, err := worker.FindAgent()
	if err != nil && (args[0] == "start" || args[0] == "revive") {
		return err
	}
	workers := worker.New(worker.Config{
		Compartment: session.Manifest,
		Launcher:    []string{binary, "run", session.Name},
		Agent:       agent,
		Bell:        hook.Bell,
		Now:         time.Now,
	})
	return action(ctx, workers, args[1:], stdout, stderr)
}

func runWorkerStart(ctx context.Context, workers worker.Workers, args []string, stdout, _ io.Writer) error {
	opts, err := parseWorkerStartArgs(args)
	if err != nil {
		return err
	}
	return workers.Start(ctx, opts, stdout)
}

func runWorkerList(ctx context.Context, workers worker.Workers, _ []string, stdout, _ io.Writer) error {
	return workers.List(ctx, stdout)
}

func runWorkerPeek(ctx context.Context, workers worker.Workers, args []string, stdout, _ io.Writer) error {
	const usage = "usage: brain worker peek <slug> [lines]"
	if len(args) == 0 || args[0] == "" {
		return errors.New(usage)
	}
	lines := defaultPeekLines
	if len(args) > 1 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 {
			return errors.New(usage + " (lines is a number)")
		}
		lines = n
	}
	return workers.Peek(ctx, args[0], lines, stdout)
}

// runWorkerAttach attaches to the worker's session, or switches to it from inside tmux.
func runWorkerAttach(ctx context.Context, workers worker.Workers, args []string, _, _ io.Writer) error {
	if len(args) == 0 || args[0] == "" {
		return errors.New("usage: brain worker attach <slug>")
	}
	if os.Getenv("TMUX") != "" {
		return workers.SwitchTo(ctx, args[0])
	}
	return workers.Attach(ctx, args[0])
}

// runWorkerSend sends the words after the slug as one message, joined by spaces, so a message
// needs no quoting.
func runWorkerSend(ctx context.Context, workers worker.Workers, args []string, _, _ io.Writer) error {
	if len(args) == 0 || args[0] == "" {
		return errors.New("usage: brain worker send <slug> <message>")
	}
	return workers.Send(ctx, args[0], strings.Join(args[1:], " "))
}

func runWorkerStop(ctx context.Context, workers worker.Workers, args []string, stdout, _ io.Writer) error {
	if len(args) == 0 || args[0] == "" {
		return errors.New("usage: brain worker stop <slug>")
	}
	return workers.Stop(ctx, args[0], stdout)
}

// parseWorkerStartArgs reads `<slug> [--dir D] [--worktree]`, with options in any order. The
// folder is the current one unless --dir names another.
func parseWorkerStartArgs(args []string) (worker.StartOptions, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return worker.StartOptions{}, err
	}
	opts := worker.StartOptions{Dir: cwd}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--dir":
			if i+1 >= len(args) {
				return opts, errors.New("--dir needs a value")
			}
			opts.Dir = args[i+1]
			i++
		case arg == "--worktree":
			opts.Worktree = true
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown option for worker start: %s", arg)
		default:
			opts.Slug = arg
		}
	}
	return opts, nil
}

// runWorkerRevive reopens unfinished workers whose tmux session ended. Only a first argument of
// --dry-run changes anything; other arguments are ignored.
func runWorkerRevive(ctx context.Context, workers worker.Workers, args []string, stdout, stderr io.Writer) error {
	dryRun := len(args) > 0 && args[0] == "--dry-run"
	return workers.Revive(ctx, dryRun, stdout, stderr)
}
