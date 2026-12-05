package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sissythem/brain-kit/internal/retire"
)

const retireUsage = "usage: brain retire <name> [--yes]"

// retireArgs are the arguments of `brain retire`.
type retireArgs struct {
	name      string
	confirmed bool
}

// runRetire prints what retiring a compartment deletes, and deletes it only when --yes is given.
func runRetire(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	parsed, err := parseRetireArgs(args)
	if err != nil {
		return err
	}
	finder, err := finderFromEnvironment()
	if err != nil {
		return err
	}
	manifest, err := finder.ByName(parsed.name)
	if err != nil {
		return err
	}
	surroundings, err := retireSurroundings()
	if err != nil {
		return err
	}
	plan, err := retire.NewPlan(manifest, surroundings)
	if err != nil {
		return err
	}
	if err := plan.Print(stdout); err != nil {
		return err
	}
	if !parsed.confirmed {
		_, err := fmt.Fprint(stdout, "\nNothing deleted. Re-run with --yes to delete the paths above.\n")
		return err
	}
	return plan.Execute(ctx, stdout, stderr)
}

// parseRetireArgs reads `<name> [--yes]`, in either order.
func parseRetireArgs(args []string) (retireArgs, error) {
	var parsed retireArgs
	for _, arg := range args {
		switch {
		case arg == "--yes":
			parsed.confirmed = true
		case strings.HasPrefix(arg, "-"):
			return retireArgs{}, fmt.Errorf("unknown option for retire: %s", arg)
		default:
			parsed.name = arg
		}
	}
	if parsed.name == "" {
		return retireArgs{}, errors.New(retireUsage)
	}
	return parsed, nil
}

// retireSurroundings reads the home folder, qmd's folders and brain-kit's own folders from the
// environment. brain-kit is protected in every place this binary can find it: a checkout named by
// $BRAIN_KIT_ROOT, the skills and templates it installs under
// $XDG_DATA_HOME/brain-kit, and the folder holding the binary, both as run (the folder of a link
// such as ~/.local/bin/brain) and with links followed (the folder the link points into).
func retireSurroundings() (retire.Surroundings, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return retire.Surroundings{}, err
	}
	binary, err := os.Executable()
	if err != nil {
		return retire.Surroundings{}, fmt.Errorf("finding the running binary: %w", err)
	}
	resolvedBinary, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return retire.Surroundings{}, fmt.Errorf("following links to the running binary: %w", err)
	}
	return retire.Surroundings{
		Home:       home,
		CacheDir:   xdgDir("XDG_CACHE_HOME", home, ".cache"),
		ConfigHome: xdgDir("XDG_CONFIG_HOME", home, ".config"),
		Engine: []string{
			os.Getenv("BRAIN_KIT_ROOT"),
			filepath.Join(xdgDir("XDG_DATA_HOME", home, ".local", "share"), "brain-kit"),
			filepath.Dir(binary),
			filepath.Dir(resolvedBinary),
		},
	}, nil
}

// xdgDir is the folder an XDG base-directory variable names, or its default under home when the
// variable is unset or empty.
func xdgDir(variable, home string, fallback ...string) string {
	if dir := os.Getenv(variable); dir != "" {
		return dir
	}
	return filepath.Join(append([]string{home}, fallback...)...)
}
