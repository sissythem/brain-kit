// Package compartment reads compartment manifests.
//
// A compartment is one Claude config directory plus one vault. Its manifest, brain.toml in the
// config directory, names the vault and holds the compartment's settings. A config directory
// without a manifest is not a compartment.
package compartment

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// Manifest is one compartment's settings.
type Manifest struct {
	Name           string
	Vault          string
	Kind           Kind
	CodeRoots      []string
	TmuxPrefix     string
	Sync           SyncMode
	DefaultProfile DefaultProfile
	// Credentials are things to revoke by hand when the compartment is retired.
	Credentials []string
	// ConfigDir is the directory the manifest was read from.
	ConfigDir string
}

// ErrNoManifest means a config directory has no manifest, so it is not a compartment.
var ErrNoManifest = errors.New("no brain.toml")

const manifestName = "brain.toml"

// Load reads the manifest in configDir. It returns ErrNoManifest when configDir has none.
func Load(configDir string) (Manifest, error) {
	manifest, err := loadTOML(filepath.Join(configDir, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, ErrNoManifest
	}
	if err != nil {
		return Manifest{}, err
	}
	manifest.ConfigDir = configDir
	return manifest, nil
}

// withDefaults fills the settings a manifest may leave out and checks the ones it may not. It is
// the one place the defaults are set: push for sync, as brain-kit always had, and warn for the
// default profile, the safer of the two.
func withDefaults(manifest Manifest) (Manifest, error) {
	if manifest.Name == "" || manifest.Vault == "" {
		return Manifest{}, errors.New("name and vault are required")
	}
	if manifest.Sync == "" {
		manifest.Sync = SyncPush
	}
	if manifest.DefaultProfile == "" {
		manifest.DefaultProfile = ProfileWarn
	}
	return manifest, nil
}
