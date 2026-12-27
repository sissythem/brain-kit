package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	brainkit "github.com/sissythem/brain-kit"
	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/provision"
)

// runNew creates, repairs or changes a compartment.
func runNew(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	opts, err := parseNewArgs(args)
	if err != nil {
		return err
	}
	setup, err := newSetup(stdout, stderr)
	if err != nil {
		return err
	}
	return provision.New(ctx, opts, setup)
}

// parseNewArgs reads `brain new <name> --kind K [--config-dir D] [--vault V] [--code-root R]...
// [--tmux-prefix P] [--sync push|pr|automerge] [--default-profile load|warn]`, with options in any order.
func parseNewArgs(args []string) (provision.NewOptions, error) {
	var opts provision.NewOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			opts.Name = arg
			continue
		}
		if i+1 >= len(args) {
			return opts, fmt.Errorf("%s needs a value", arg)
		}
		value := args[i+1]
		i++
		if err := setNewOption(&opts, arg, value); err != nil {
			return opts, err
		}
	}
	return opts, nil
}

func setNewOption(opts *provision.NewOptions, option, value string) error {
	switch option {
	case "--kind":
		kind := compartment.Kind(value)
		if kind != compartment.KindWork && kind != compartment.KindProject && kind != compartment.KindPersonal {
			return fmt.Errorf("kind must be one of: work project personal")
		}
		opts.Kind = kind
	case "--sync":
		sync := compartment.SyncMode(value)
		if sync != compartment.SyncPush && !sync.UsesPullRequests() {
			return fmt.Errorf("--sync must be push, pr or automerge: '%s'", value)
		}
		opts.Sync = sync
	case "--default-profile":
		profile := compartment.DefaultProfile(value)
		if profile != compartment.ProfileLoad && profile != compartment.ProfileWarn {
			return fmt.Errorf("--default-profile must be load or warn: '%s'", value)
		}
		opts.DefaultProfile = profile
	case "--config-dir":
		opts.ConfigDir = value
	case "--vault":
		opts.Vault = value
	case "--code-root":
		opts.CodeRoots = append(opts.CodeRoots, value)
	case "--tmux-prefix":
		opts.TmuxPrefix = value
	default:
		return fmt.Errorf("unknown option for new: %s", option)
	}
	return nil
}

// newSetup gathers what `brain new` needs: the home folder, the path the hooks run brain by (see
// hookBinary), and the skills and templates: from a checkout named by $BRAIN_KIT_ROOT, for working
// on brain-kit itself, or else installed from the binary.
func newSetup(stdout, stderr io.Writer) (provision.Setup, error) {
	finder, err := finderFromEnvironment()
	if err != nil {
		return provision.Setup{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return provision.Setup{}, err
	}
	running, err := os.Executable()
	if err != nil {
		return provision.Setup{}, fmt.Errorf("finding the running binary: %w", err)
	}
	dataDir := xdgDir("XDG_DATA_HOME", home, ".local", "share")
	assetsRoot, err := provision.InstallAssets(brainkit.Assets, dataDir, buildVersion(), os.Getenv("BRAIN_KIT_ROOT"))
	if err != nil {
		return provision.Setup{}, err
	}
	return provision.Setup{
		Home: home, Finder: finder, Binary: hookBinary(running), AssetsRoot: assetsRoot,
		NewSearcher: searcherOrTextMatch, Out: stdout, Warnings: stderr,
	}, nil
}
