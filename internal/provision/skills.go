// Package provision sets compartments up: the files brain-kit installs into them and, later in
// the port, `brain new` and `brain guard`.
package provision

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/frontmatter"
)

// InstallAssets writes the embedded skills and templates to dataDir/<version>/ and returns that
// folder. Each version has its own folder, so an upgrade never changes a skill under a running
// session; the files are rewritten every time, so a local build always installs what it holds.
//
// With kitRoot set ($BRAIN_KIT_ROOT, a checkout of brain-kit), it writes nothing and returns
// kitRoot, so edits to a skill take effect without a rebuild.
func InstallAssets(assets fs.FS, dataDir, version, kitRoot string) (string, error) {
	if kitRoot != "" {
		return kitRoot, nil
	}
	root := filepath.Join(dataDir, "brain-kit", version)
	err := fs.WalkDir(assets, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, err := fs.ReadFile(assets, path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
	if err != nil {
		return "", fmt.Errorf("installing skills and templates in %s: %w", root, err)
	}
	return root, nil
}

// LinkSkills links each skill meant for the compartment's kind into configDir/skills, and removes
// links to the others, so changing a kind is one command. A skill's `applies_to:` frontmatter
// lists the kinds it is for; without it, the skill is for every kind. A compartment without a
// kind gets only the skills for every kind, and a warning saying so.
func LinkSkills(skillsDir, configDir string, kind compartment.Kind, warnings io.Writer) error {
	if kind == compartment.KindUnset {
		_, _ = fmt.Fprintf(warnings, "brain: %s has no kind; only shared skills linked (re-run with --kind)\n", filepath.Base(configDir))
	}
	linksDir := filepath.Join(configDir, "skills")
	if err := os.MkdirAll(linksDir, 0o755); err != nil {
		return err
	}
	skills, err := os.ReadDir(skillsDir)
	if err != nil {
		return err
	}
	for _, skill := range skills {
		if !skill.IsDir() {
			continue
		}
		if err := linkSkill(filepath.Join(skillsDir, skill.Name()), filepath.Join(linksDir, skill.Name()), kind); err != nil {
			return err
		}
	}
	return nil
}

// linkSkill points link at skill when the skill fits kind, and removes link when it does not. A
// file or folder the user put there themselves is left alone in both cases.
func linkSkill(skill, link string, kind compartment.Kind) error {
	fits, err := skillFitsKind(skill, kind)
	if err != nil {
		return err
	}
	existing, err := whatIsAt(link)
	if err != nil {
		return err
	}
	switch {
	case existing == userEntry:
		return nil
	case existing == symlink:
		if err := os.Remove(link); err != nil || !fits {
			return err
		}
	case !fits:
		return nil
	}
	return os.Symlink(skill, link)
}

// entry is what occupies a skill link's path.
type entry int

const (
	nothing entry = iota
	symlink
	userEntry
)

func whatIsAt(path string) (entry, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nothing, nil
	case err != nil:
		return nothing, err
	case info.Mode()&os.ModeSymlink != 0:
		return symlink, nil
	}
	return userEntry, nil
}

// skillFitsKind reads the skill's applies_to: line, a list such as `work, project` (brackets
// allowed). An empty list or `all` means every kind; a compartment without a kind fits only those.
func skillFitsKind(skill string, kind compartment.Kind) (bool, error) {
	value, err := frontmatter.Value(filepath.Join(skill, "SKILL.md"), "applies_to")
	if err != nil {
		return false, err
	}
	value = strings.NewReplacer("[", "", "]", "").Replace(value)
	kinds := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
	if len(kinds) == 0 || (len(kinds) == 1 && kinds[0] == "all") {
		return true, nil
	}
	for _, k := range kinds {
		if kind != compartment.KindUnset && compartment.Kind(k) == kind {
			return true, nil
		}
	}
	return false, nil
}
