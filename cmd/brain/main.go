// Command brain manages compartmentalised second brains for Claude Code: one Claude profile, one
// vault of notes and one set of flow rules per part of a person's life. `brain help` lists the
// commands.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// command runs one brain command with the arguments after its name.
type command func(ctx context.Context, args []string, stdout, stderr io.Writer) error

// commands holds every command. A name missing from it is an error that points to `brain help`.
var commands = map[string]command{
	"guard":   runGuard,
	"hook":    runHook,
	"list":    runList,
	"new":     runNew,
	"path":    runPath,
	"reindex": runReindex,
	"retire":  runRetire,
	"run":     runRun,
	"search":  runSearch,
	"version": runVersion,
	"worker":  runWorker,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "brain: %v\n", err)
		os.Exit(1)
	}
}

// run is main without the process around it, so tests call it directly and deferred cleanup in
// every command runs before main exits.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if isHelp(args) {
		return printUsage(stdout)
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command '%s' (try: brain help)", args[0])
	}
	return cmd(ctx, args[1:], stdout, stderr)
}
