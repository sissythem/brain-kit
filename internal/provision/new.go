package provision

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/search"
)

// NewOptions are the options of `brain new`. An empty value is an option that was not given: for
// an existing compartment, only the options given change it.
type NewOptions struct {
	Name           string
	Kind           compartment.Kind
	ConfigDir      string
	Vault          string
	CodeRoots      []string
	TmuxPrefix     string
	Sync           compartment.SyncMode
	DefaultProfile compartment.DefaultProfile
}

// Setup is what `brain new` needs from its surroundings.
type Setup struct {
	Home   string
	Finder compartment.Finder
	// Binary is the brain binary the hooks in settings.json run.
	Binary string
	// AssetsRoot holds skills/ and templates/: a brain-kit checkout, or the folder InstallAssets
	// wrote them to.
	AssetsRoot  string
	NewSearcher func(compartment.Manifest) search.Searcher
	Out         io.Writer
	Warnings    io.Writer
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// New creates a compartment, or repairs or changes an existing one. Every step can run again, so
// re-running it after an upgrade refreshes the hooks, skill links and brain rules. Every option is
// checked before anything is written.
func New(ctx context.Context, opts NewOptions, setup Setup) error {
	opts = opts.withDefaults(setup.Home)
	isNew, err := check(opts, setup.Finder)
	if err != nil {
		return err
	}
	if err := createVault(ctx, opts, setup.AssetsRoot); err != nil {
		return fmt.Errorf("creating the vault: %w", err)
	}
	if err := createConfigDir(opts.ConfigDir); err != nil {
		return err
	}
	if err := writeManifest(opts, isNew); err != nil {
		return fmt.Errorf("writing the manifest: %w", err)
	}
	manifest, err := compartment.Load(opts.ConfigDir)
	if err != nil {
		return err
	}
	if err := setUpProfile(ctx, manifest, setup); err != nil {
		return err
	}
	_, err = fmt.Fprintf(setup.Out, "compartment %s ready\n  config dir: %s\n  vault:      %s\n", manifest.Name, manifest.ConfigDir, manifest.Vault)
	return err
}

// setUpProfile writes what the compartment's Claude profile needs: hooks, skill links, brain
// rules, a search index and a .envrc in every code root the manifest lists, so a repair without
// --code-root still restores a .envrc that went missing.
func setUpProfile(ctx context.Context, manifest compartment.Manifest, setup Setup) error {
	if err := InstallHooks(manifest.ConfigDir, setup.Binary); err != nil {
		return err
	}
	if err := LinkSkills(filepath.Join(setup.AssetsRoot, "skills"), manifest.ConfigDir, manifest.Kind, setup.Warnings); err != nil {
		return fmt.Errorf("linking skills: %w", err)
	}
	template, err := os.ReadFile(filepath.Join(setup.AssetsRoot, "templates", "CLAUDE.brain.md"))
	if err != nil {
		return err
	}
	if err := SeedInstructions(manifest.ConfigDir, template); err != nil {
		return err
	}
	if err := setup.NewSearcher(manifest).Register(ctx); err != nil {
		return err
	}
	for _, root := range manifest.CodeRoots {
		if err := WriteEnvrc(root, manifest.ConfigDir, setup.Home, setup.Warnings); err != nil {
			return err
		}
	}
	return nil
}

func (o NewOptions) withDefaults(home string) NewOptions {
	if o.ConfigDir == "" {
		o.ConfigDir = filepath.Join(home, ".claude-"+o.Name)
	}
	if o.Vault == "" {
		o.Vault = filepath.Join(home, "brains", o.Name, "vault")
	}
	if o.TmuxPrefix == "" && o.Name != "" {
		o.TmuxPrefix = o.Name[:1] + "-"
	}
	return o
}

// check refuses options that would make a broken compartment, and reports whether the
// compartment is new.
func check(o NewOptions, finder compartment.Finder) (bool, error) {
	if !namePattern.MatchString(o.Name) {
		return false, fmt.Errorf("name must be lower-case letters, digits or dashes: '%s'", o.Name)
	}
	if err := checkEnvrcValue(o.ConfigDir); err != nil {
		return false, err
	}
	_, err := compartment.Load(o.ConfigDir)
	if !errors.Is(err, compartment.ErrNoManifest) {
		return false, err
	}
	if o.Kind == compartment.KindUnset {
		return false, errors.New("a new compartment needs --kind (work project personal)")
	}
	return true, checkTmuxPrefix(o.TmuxPrefix, finder)
}

// checkTmuxPrefix refuses a prefix that overlaps another compartment's. Worker sessions are found,
// and closed at retirement, by prefix, so `a-` next to `a-` or `a-b-` would close each other's.
func checkTmuxPrefix(prefix string, finder compartment.Finder) error {
	manifests, err := finder.All()
	if err != nil {
		return err
	}
	for _, other := range manifests {
		if other.TmuxPrefix != "" && (strings.HasPrefix(other.TmuxPrefix, prefix) || strings.HasPrefix(prefix, other.TmuxPrefix)) {
			return fmt.Errorf("tmux prefix '%s' overlaps '%s' of compartment '%s'; choose another with --tmux-prefix", prefix, other.TmuxPrefix, other.Name)
		}
	}
	return nil
}

// createVault adds the template's files the vault does not have yet, then makes it a git
// repository with a first commit, unless it is one already (a cloned vault).
func createVault(ctx context.Context, o NewOptions, assetsRoot string) error {
	if err := copyMissing(filepath.Join(assetsRoot, "templates", "vault"), o.Vault); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(o.Vault, ".git")); err == nil {
		return nil
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "chore: create " + o.Name + " vault"}} {
		if out, err := exec.CommandContext(ctx, "git", append([]string{"-C", o.Vault}, args...)...).CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// copyMissing copies each file under template to the same place under target, unless target has
// it already.
func copyMissing(template, target string) error {
	return filepath.WalkDir(template, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(template, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		if _, err := os.Stat(dest); err == nil {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, content, 0o644)
	})
}

// createConfigDir makes the profile's folder, readable only by its owner: it holds the profile's
// Claude login.
func createConfigDir(configDir string) error {
	if err := os.MkdirAll(filepath.Join(configDir, "skills"), 0o755); err != nil {
		return err
	}
	return os.Chmod(configDir, 0o700)
}

// writeManifest creates the manifest of a new compartment, or changes the settings given for an
// existing one.
func writeManifest(o NewOptions, isNew bool) error {
	if isNew {
		return compartment.Create(compartment.Manifest{
			Name: o.Name, Vault: o.Vault, Kind: o.Kind, CodeRoots: o.CodeRoots, TmuxPrefix: o.TmuxPrefix,
			Sync: o.Sync, DefaultProfile: o.DefaultProfile, ConfigDir: o.ConfigDir,
		})
	}
	if o.Kind != compartment.KindUnset {
		if err := compartment.SetKind(o.ConfigDir, o.Kind); err != nil {
			return err
		}
	}
	if o.DefaultProfile != "" {
		if err := compartment.SetDefaultProfile(o.ConfigDir, o.DefaultProfile); err != nil {
			return err
		}
	}
	if len(o.CodeRoots) > 0 {
		return compartment.AddCodeRoots(o.ConfigDir, o.CodeRoots)
	}
	return nil
}
