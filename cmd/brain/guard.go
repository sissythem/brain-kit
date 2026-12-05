package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/sissythem/brain-kit/internal/provision"
)

// runGuard gives a profile that is not a compartment, ~/.claude by default, the brain hooks.
func runGuard(_ context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: brain guard [config dir]")
	}
	setup, err := newSetup(stdout, stderr)
	if err != nil {
		return err
	}
	configDir := filepath.Join(setup.Home, ".claude")
	if len(args) == 1 {
		configDir = args[0]
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return err
	}
	return provision.Guard(configDir, setup)
}
