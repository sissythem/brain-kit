// Package search finds notes in a compartment's vault: with qmd when the vault has a qmd index,
// and with a case-insensitive text match otherwise.
package search

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sissythem/brain-kit/internal/frontmatter"
)

// Searcher searches one compartment's vault.
type Searcher struct {
	name     string
	vault    string
	qmd      string
	cacheDir string
}

// Config says where a compartment's notes and search index are.
type Config struct {
	// Name is the compartment's name, which also names its qmd index.
	Name  string
	Vault string
	// QMD is the path to the qmd command, or empty when it is not installed.
	QMD string
	// CacheDir is $XDG_CACHE_HOME, or ~/.cache without it; qmd keeps its indexes under it.
	CacheDir string
}

// New returns a Searcher for the compartment cfg describes.
func New(cfg Config) Searcher {
	return Searcher{name: cfg.Name, vault: cfg.Vault, qmd: cfg.QMD, cacheDir: cfg.CacheDir}
}

// IndexFile is where qmd keeps the index of the compartment called name, under cacheDir
// ($XDG_CACHE_HOME, or ~/.cache without it).
func IndexFile(cacheDir, name string) string {
	return filepath.Join(cacheDir, "qmd", name+".sqlite")
}

// ConfigFile is where qmd keeps the collections of the index called name, under configHome
// ($XDG_CONFIG_HOME, or ~/.config without it).
func ConfigFile(configHome, name string) string {
	return filepath.Join(configHome, "qmd", name+".yml")
}

// Search writes up to limit notes that match query: qmd's results when the vault is indexed,
// otherwise the paths of the markdown files that contain query, ignoring case.
func (s Searcher) Search(ctx context.Context, w io.Writer, query string, limit int) error {
	if s.hasIndex() {
		return s.runQMD(ctx, w, "search", query, "-n", fmt.Sprint(limit), "--format", "md", "--full-path")
	}
	notes, err := s.matchingNotes(query)
	if err != nil {
		return err
	}
	return writeLines(w, notes, limit)
}

// SearchProject writes up to limit notes whose frontmatter says `project: <project>` and that
// contain query, newest first. It is a focus filter inside one compartment, not a boundary.
func (s Searcher) SearchProject(w io.Writer, project, query string, limit int) error {
	notes, err := s.matchingNotes(query)
	if err != nil {
		return err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(notes)))
	var inProject []string
	for _, note := range notes {
		value, err := frontmatter.Value(note, "project")
		if err != nil {
			return err
		}
		if value == project {
			inProject = append(inProject, note)
		}
	}
	return writeLines(w, inProject, limit)
}

// Register creates the compartment's qmd index for its vault, when qmd is installed and the
// index does not exist yet. Without qmd there is nothing to do: search falls back to a text match.
func (s Searcher) Register(ctx context.Context) error {
	if s.qmd == "" || s.hasIndex() {
		return nil
	}
	return s.runQMD(ctx, io.Discard, "collection", "add", s.vault, "--name", "vault")
}

// Reindex brings the vault's qmd index up to date. Without an index there is nothing to do.
func (s Searcher) Reindex(ctx context.Context) error {
	if !s.hasIndex() {
		return nil
	}
	return s.runQMD(ctx, io.Discard, "update")
}

// hasIndex reports whether qmd is installed and has an index for this compartment.
func (s Searcher) hasIndex() bool {
	if s.qmd == "" {
		return false
	}
	_, err := os.Stat(IndexFile(s.cacheDir, s.name))
	return err == nil
}

// runQMD runs qmd on this compartment's index. qmd's own messages are discarded, so only its
// results reach w.
func (s Searcher) runQMD(ctx context.Context, w io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, s.qmd, append([]string{"--index", s.name}, args...)...)
	cmd.Stdout = w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("qmd %s: %w", args[0], err)
	}
	return nil
}

// matchingNotes returns the markdown files in the vault that contain query, ignoring case, in
// path order.
func (s Searcher) matchingNotes(query string) ([]string, error) {
	needle := strings.ToLower(query)
	var notes []string
	err := filepath.WalkDir(s.vault, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(string(content)), needle) {
			notes = append(notes, path)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return notes, err
}

// writeLines writes up to limit lines.
func writeLines(w io.Writer, lines []string, limit int) error {
	for i, line := range lines {
		if i == limit {
			break
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}
