package compartment

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Finder finds the compartments in one home directory, and the one a session belongs to.
type Finder struct {
	home string
	// activeConfigDir is the profile in use: $CLAUDE_CONFIG_DIR, or ~/.claude without it.
	activeConfigDir string
}

// LoadedBy says how a session's compartment was found.
type LoadedBy string

// A session's compartment is its profile's own, or the one whose folder it started in.
const (
	LoadedByProfile LoadedBy = "profile"
	LoadedByFolder  LoadedBy = "folder"
)

// Session is the compartment a session belongs to.
type Session struct {
	Manifest
	LoadedBy LoadedBy
}

// ErrNoCompartment means the profile is not a compartment and the folder belongs to none.
var ErrNoCompartment = errors.New("no compartment active")

// GuardedError means the folder belongs to a compartment that keeps its brain to its own profile
// (default profile "warn"), and the session runs with another profile.
type GuardedError struct {
	Name string
}

func (e *GuardedError) Error() string {
	return fmt.Sprintf("this folder belongs to compartment '%s', which is not loaded from another profile", e.Name)
}

// NewFinder returns a Finder for the compartments under home, with activeConfigDir as the
// profile in use.
func NewFinder(home, activeConfigDir string) Finder {
	return Finder{home: home, activeConfigDir: activeConfigDir}
}

// ActiveConfigDir is the profile in use.
func (f Finder) ActiveConfigDir() string {
	return f.activeConfigDir
}

// All returns every compartment under the home directory: ~/.claude and each ~/.claude-*
// directory that holds a manifest, sorted by directory. A manifest that cannot be read is an
// error, rather than a compartment left out of the list.
func (f Finder) All() ([]Manifest, error) {
	candidates, err := filepath.Glob(filepath.Join(f.home, ".claude-*"))
	if err != nil {
		return nil, err
	}
	sort.Strings(candidates)
	candidates = append([]string{filepath.Join(f.home, ".claude")}, candidates...)

	var manifests []Manifest
	for _, configDir := range candidates {
		manifest, err := Load(configDir)
		if errors.Is(err, ErrNoManifest) {
			continue
		}
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, manifest)
	}
	return manifests, nil
}

// ByName returns the compartment called name.
func (f Finder) ByName(name string) (Manifest, error) {
	manifests, err := f.All()
	if err != nil {
		return Manifest{}, err
	}
	for _, manifest := range manifests {
		if manifest.Name == name {
			return manifest, nil
		}
	}
	return Manifest{}, fmt.Errorf("no compartment named '%s'", name)
}

// Session returns the compartment of a session that started in folder: the profile's own, or
// else the compartment whose code root or vault holds the folder, if that compartment allows
// loading from another profile. It returns ErrNoCompartment when there is neither, and a
// *GuardedError when the folder's compartment does not allow it.
func (f Finder) Session(folder string) (Session, error) {
	manifest, err := Load(f.activeConfigDir)
	if err == nil {
		return Session{Manifest: manifest, LoadedBy: LoadedByProfile}, nil
	}
	if !errors.Is(err, ErrNoManifest) {
		return Session{}, err
	}
	owner, found, err := f.owner(folder)
	if err != nil {
		return Session{}, err
	}
	if !found {
		return Session{}, ErrNoCompartment
	}
	if owner.DefaultProfile != ProfileLoad {
		return Session{}, &GuardedError{Name: owner.Name}
	}
	return Session{Manifest: owner, LoadedBy: LoadedByFolder}, nil
}

// owner returns the compartment whose code root or vault holds folder. When several do, the
// deepest one wins, so one compartment can claim the home folder and another a folder inside it;
// at equal depth the first by config directory wins.
func (f Finder) owner(folder string) (Manifest, bool, error) {
	manifests, err := f.All()
	if err != nil {
		return Manifest{}, false, err
	}
	folder = resolve(folder)
	var owner Manifest
	deepest := 0
	for _, manifest := range manifests {
		if length := holdingRootLength(manifest, folder); length > deepest {
			owner, deepest = manifest, length
		}
	}
	return owner, deepest > 0, nil
}

// holdingRootLength returns the length of the compartment's deepest code root or vault that is a
// resolved folder or holds it, or 0 when none does. Roots holding the same folder are all
// prefixes of it, so the longest is the deepest.
func holdingRootLength(manifest Manifest, folder string) int {
	longest := 0
	for _, root := range append(append([]string{}, manifest.CodeRoots...), manifest.Vault) {
		root = resolve(root)
		if folder == root || strings.HasPrefix(folder, root+string(filepath.Separator)) {
			longest = max(longest, len(root))
		}
	}
	return longest
}

// resolve follows symlinks, so a folder reached through a link matches the root it points into.
// A path that does not exist is returned cleaned but otherwise as is.
func resolve(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}
