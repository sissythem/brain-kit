package provision

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// brainSection finds the brain section brain-kit adds to CLAUDE.md, by its heading.
var brainSection = regexp.MustCompile(`(?m)^## Brain`)

// SeedInstructions adds the brain section (template, from templates/CLAUDE.brain.md) to the end of
// configDir/CLAUDE.md, keeping what the file already holds. A file that has the section already is
// left as it is, so re-running `brain new` never duplicates it or overwrites the user's edits.
func SeedInstructions(configDir string, template []byte) error {
	path := filepath.Join(configDir, "CLAUDE.md")
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if brainSection.Match(content) {
		return nil
	}
	if len(content) > 0 {
		content = append(content, '\n')
	}
	return os.WriteFile(path, append(content, template...), 0o600)
}
