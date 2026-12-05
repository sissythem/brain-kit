// Package retire removes everything a compartment owns: its config directory, its vault, its
// search index, the .envrc files brain-kit wrote in its code roots, and its tmux sessions.
//
// Deleting is done in two steps so that a caller can show the plan and stop: NewPlan works out
// what would go and refuses a plan that reaches a protected path, and Plan.Execute deletes it.
package retire

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/search"
)

// bell is put in front of a tmux session's name while Claude waits for the user (see the bell
// hook). A waiting session still belongs to its compartment.
const bell = "🔔 "

// Surroundings says where a compartment's files are outside its config directory and vault, and
// which folders a retirement may never delete.
type Surroundings struct {
	Home string
	// CacheDir is $XDG_CACHE_HOME, or ~/.cache without it; qmd keeps its indexes under it.
	CacheDir string
	// ConfigHome is $XDG_CONFIG_HOME, or ~/.config without it; qmd keeps its collections under it.
	ConfigHome string
	// Engine holds brain-kit's own folders: its checkout or installed assets, and the folder
	// holding the running binary.
	Engine []string
}

// Plan is what retiring one compartment deletes.
type Plan struct {
	name        string
	targets     []string
	searchIndex string
	searchConf  string
	tmuxPrefix  string
	credentials []string
}

// NewPlan works out what retiring the compartment deletes. It refuses, with an error, a plan that
// would delete the root folder, the home folder, ~/.claude or brain-kit itself, or a folder that
// holds one of them, even when a target reaches it through a symlink.
func NewPlan(manifest compartment.Manifest, s Surroundings) (Plan, error) {
	plan := Plan{
		name:        manifest.Name,
		searchIndex: search.IndexFile(s.CacheDir, manifest.Name),
		searchConf:  search.ConfigFile(s.ConfigHome, manifest.Name),
		tmuxPrefix:  manifest.TmuxPrefix,
		credentials: manifest.Credentials,
	}
	plan.targets = append([]string{manifest.ConfigDir, vaultHome(manifest, s.Home), plan.searchIndex, plan.searchConf},
		ownEnvrcFiles(manifest.CodeRoots)...)
	if err := refuseProtected(plan.targets, protectedPaths(s)); err != nil {
		return Plan{}, fmt.Errorf("refusing to retire '%s': %w", manifest.Name, err)
	}
	return plan, nil
}

// Print writes the plan: each target that exists, with where it points when it is a link, then
// the tmux sessions that would be closed. It deletes nothing.
func (p Plan) Print(w io.Writer) error {
	if _, err := fmt.Fprintf(w, "Retiring compartment %s would delete:\n", p.name); err != nil {
		return err
	}
	for _, target := range p.existingTargets() {
		line := "  " + target + "\n"
		if isLink(target) {
			line = fmt.Sprintf("  %s -> %s (link and target)\n", target, resolve(target))
		}
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "  tmux sessions named %s*\n", p.tmuxPrefix)
	return err
}

// Execute closes the compartment's tmux sessions, deletes every target, and writes to stdout what
// is left to do by hand. tmux's own complaints, such as a session that ended in the meantime, go
// to stderr and do not stop the deletion.
func (p Plan) Execute(ctx context.Context, stdout, stderr io.Writer) error {
	if err := p.closeTmuxSessions(ctx, stderr); err != nil {
		return err
	}
	if err := p.deleteTargets(); err != nil {
		return err
	}
	return p.printChecklist(stdout)
}

// vaultHome is the folder made for the compartment's vault: ~/brains/<name> when the vault is at
// the default ~/brains/<name>/vault. Only that exact parent is claimed, so a vault cloned into,
// for instance, ~/code/<name>/vault keeps its siblings.
func vaultHome(manifest compartment.Manifest, home string) string {
	parent := filepath.Dir(filepath.Clean(manifest.Vault))
	if parent == filepath.Join(home, "brains", manifest.Name) {
		return parent
	}
	return manifest.Vault
}

// ownEnvrcFiles are the code roots' .envrc files that carry brain-kit's marker. Any other .envrc
// is the user's own and stays.
func ownEnvrcFiles(codeRoots []string) []string {
	var files []string
	for _, root := range codeRoots {
		path := filepath.Join(root, ".envrc")
		content, err := os.ReadFile(path)
		if err == nil && bytes.Contains(content, []byte(compartment.EnvrcMarker)) {
			files = append(files, path)
		}
	}
	return files
}

// protectedPaths are the folders no retirement may delete, resolved so that a link to one of them
// is recognised.
func protectedPaths(s Surroundings) []string {
	paths := []string{"/", resolve(s.Home), resolve(filepath.Join(s.Home, ".claude"))}
	for _, engine := range s.Engine {
		if engine != "" {
			paths = append(paths, resolve(engine))
		}
	}
	return paths
}

// refuseProtected returns an error naming the first target that is not an absolute path, is a
// protected path, or holds one. Targets are compared after following symlinks, because deleting a
// link to a folder deletes the folder too.
func refuseProtected(targets, protected []string) error {
	for _, target := range targets {
		if !filepath.IsAbs(target) {
			return fmt.Errorf("%s is not an absolute path", target)
		}
		resolved := resolve(target)
		for _, path := range protected {
			if resolved == path {
				return fmt.Errorf("it would delete protected path %s", resolved)
			}
			if strings.HasPrefix(path, resolved+string(filepath.Separator)) {
				return fmt.Errorf("it would delete %s, which holds protected path %s", resolved, path)
			}
		}
	}
	return nil
}

func (p Plan) existingTargets() []string {
	var existing []string
	for _, target := range p.targets {
		if _, err := os.Lstat(target); err == nil {
			existing = append(existing, target)
		}
	}
	return existing
}

// closeTmuxSessions closes every tmux session whose name, without the bell, starts with the
// compartment's prefix. Without tmux, without a prefix or without a tmux server, there is nothing
// to close.
func (p Plan) closeTmuxSessions(ctx context.Context, stderr io.Writer) error {
	if p.tmuxPrefix == "" {
		return nil
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		return nil
	}
	// tmux exits non-zero when no server is running, which means no sessions.
	out, _ := exec.CommandContext(ctx, "tmux", "list-sessions", "-F", "#S").Output()
	for _, session := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimPrefix(session, bell), p.tmuxPrefix) {
			continue
		}
		// The "=" asks tmux for this exact name, rather than any session it starts.
		kill := exec.CommandContext(ctx, "tmux", "kill-session", "-t", "="+session)
		kill.Stderr = stderr
		_ = kill.Run()
	}
	return ctx.Err()
}

// deleteTargets deletes every target, then the files qmd keeps beside its index and config: the
// index's -shm and -wal journals and any copy of the config with a further extension.
func (p Plan) deleteTargets() error {
	for _, target := range p.targets {
		if err := deletePath(target); err != nil {
			return err
		}
	}
	for _, journal := range []string{p.searchIndex + "-shm", p.searchIndex + "-wal"} {
		if err := os.Remove(journal); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("deleting %s: %w", journal, err)
		}
	}
	return deleteWithPrefix(p.searchConf + ".")
}

// deletePath deletes a file or folder. A link to a folder (a compartment kept on another
// partition) loses both the link and the folder it points to.
func deletePath(path string) error {
	if isLink(path) {
		if err := os.RemoveAll(resolve(path)); err != nil {
			return fmt.Errorf("deleting %s: %w", resolve(path), err)
		}
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("deleting %s: %w", path, err)
	}
	return nil
}

// deleteWithPrefix deletes the files in prefix's folder whose path starts with prefix.
func deleteWithPrefix(prefix string) error {
	dir := filepath.Dir(prefix)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", dir, err)
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if !strings.HasPrefix(path, prefix) || entry.IsDir() {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("deleting %s: %w", path, err)
		}
	}
	return nil
}

func (p Plan) printChecklist(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "\nCompartment %s deleted. Still to do by hand:\n", p.name)
	b.WriteString("  - remove any remote or backup copy of the vault\n")
	for _, credential := range p.credentials {
		fmt.Fprintf(&b, "  - revoke: %s\n", credential)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// resolve follows symlinks: a folder is resolved fully,
// a file keeps its own name in its resolved folder (so a linked file is deleted as a link, never
// its target), and a path that does not exist is returned as it is.
func resolve(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path
	}
	if info.IsDir() {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return path
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return path
	}
	return filepath.Join(dir, filepath.Base(path))
}
