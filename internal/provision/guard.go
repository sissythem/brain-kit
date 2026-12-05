package provision

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// Guard gives a profile that is not a compartment (~/.claude, which the desktop app and IDEs use)
// the brain hooks and the skills meant for every kind. Its sessions then load the compartment
// whose folder they start in when that compartment allows it, and are warned otherwise. A
// compartment's own profile is refused: its hooks already apply.
func Guard(configDir string, setup Setup) error {
	_, err := compartment.Load(configDir)
	if err == nil {
		return fmt.Errorf("%s is a compartment; its own hooks already apply", configDir)
	}
	if !errors.Is(err, compartment.ErrNoManifest) {
		return err
	}
	if err := os.MkdirAll(filepath.Join(configDir, "skills"), 0o755); err != nil {
		return err
	}
	if err := InstallHooks(configDir, setup.Binary); err != nil {
		return err
	}
	// Linking for no kind warns that the profile has none, which is the point of a guarded profile.
	if err := LinkSkills(filepath.Join(setup.AssetsRoot, "skills"), configDir, compartment.KindUnset, io.Discard); err != nil {
		return fmt.Errorf("linking skills: %w", err)
	}
	_, err = fmt.Fprintf(setup.Out, "brain hooks and shared skills installed in %s\n", configDir)
	return err
}
