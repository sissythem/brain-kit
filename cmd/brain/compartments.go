package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// runList prints every compartment on this machine, one line each.
func runList(_ context.Context, _ []string, stdout, _ io.Writer) error {
	finder, err := finderFromEnvironment()
	if err != nil {
		return err
	}
	manifests, err := finder.All()
	if err != nil {
		return err
	}
	for _, m := range manifests {
		kind := string(m.Kind)
		if kind == "" {
			kind = "unset"
		}
		if _, err := fmt.Fprintf(stdout, "%-16s kind=%-9s config=%s vault=%s\n", m.Name, kind, m.ConfigDir, m.Vault); err != nil {
			return err
		}
	}
	return nil
}

// runPath prints the vault of the session's compartment.
func runPath(_ context.Context, _ []string, stdout, _ io.Writer) error {
	session, err := activeSession()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, session.Vault)
	return err
}

// activeSession is the compartment of the current folder's session. Its errors say what to do:
// which profile to start, or that the folder belongs to no compartment.
func activeSession() (compartment.Session, error) {
	finder, err := finderFromEnvironment()
	if err != nil {
		return compartment.Session{}, err
	}
	folder, err := os.Getwd()
	if err != nil {
		return compartment.Session{}, err
	}
	session, err := finder.Session(folder)
	var guarded *compartment.GuardedError
	switch {
	case errors.As(err, &guarded):
		return compartment.Session{}, fmt.Errorf("this folder belongs to compartment '%s', which is not loaded from %s; start it with: brain run %s",
			guarded.Name, finder.ActiveConfigDir(), guarded.Name)
	case errors.Is(err, compartment.ErrNoCompartment):
		return compartment.Session{}, fmt.Errorf("no compartment active: %s has no brain.toml and %s is in no compartment's folder",
			finder.ActiveConfigDir(), folder)
	}
	return session, err
}

// finderFromEnvironment reads the home directory and the profile in use: $HOME, and
// $CLAUDE_CONFIG_DIR or else ~/.claude, the folder Claude Code itself uses without it.
func finderFromEnvironment() (compartment.Finder, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return compartment.Finder{}, err
	}
	activeConfigDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if activeConfigDir == "" {
		activeConfigDir = filepath.Join(home, ".claude")
	}
	return compartment.NewFinder(home, activeConfigDir), nil
}
