package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/search"
)

const searchUsage = "usage: brain search [--project <slug>] <query> [n]"

// defaultSearchLimit is how many notes a search returns when no limit is given.
const defaultSearchLimit = 5

// searchArgs are the arguments of `brain search`.
type searchArgs struct {
	project string
	query   string
	limit   int
}

// runSearch searches the session's vault, or one project's notes in it with --project.
func runSearch(ctx context.Context, args []string, stdout, _ io.Writer) error {
	parsed, err := parseSearchArgs(args)
	if err != nil {
		return err
	}
	searcher, err := activeSearcher()
	if err != nil {
		return err
	}
	if parsed.project != "" {
		return searcher.SearchProject(stdout, parsed.project, parsed.query, parsed.limit)
	}
	return searcher.Search(ctx, stdout, parsed.query, parsed.limit)
}

// runReindex brings the session's search index up to date.
func runReindex(ctx context.Context, _ []string, _, _ io.Writer) error {
	searcher, err := activeSearcher()
	if err != nil {
		return err
	}
	return searcher.Reindex(ctx)
}

// parseSearchArgs reads `[--project <slug>] <query> [n]`, with --project first.
func parseSearchArgs(args []string) (searchArgs, error) {
	parsed := searchArgs{limit: defaultSearchLimit}
	if len(args) > 0 && args[0] == "--project" {
		if len(args) < 2 {
			return searchArgs{}, errors.New(searchUsage)
		}
		parsed.project, args = args[1], args[2:]
	}
	if len(args) == 0 || len(args) > 2 || args[0] == "" {
		return searchArgs{}, errors.New(searchUsage)
	}
	parsed.query = args[0]
	if len(args) == 2 {
		limit, err := strconv.Atoi(args[1])
		if err != nil || limit < 1 {
			return searchArgs{}, errors.New(searchUsage + " (n is a positive number)")
		}
		parsed.limit = limit
	}
	return parsed, nil
}

// activeSearcher is a Searcher for the session's compartment.
func activeSearcher() (search.Searcher, error) {
	session, err := activeSession()
	if err != nil {
		return search.Searcher{}, err
	}
	return newSearcher(session.Manifest)
}

// newSearcher reads where qmd and its indexes are from the environment.
func newSearcher(manifest compartment.Manifest) (search.Searcher, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return search.Searcher{}, err
	}
	return search.New(search.Config{
		Name:     manifest.Name,
		Vault:    manifest.Vault,
		QMD:      search.FindQMD(os.Getenv("BRAIN_QMD"), home),
		CacheDir: xdgDir("XDG_CACHE_HOME", home, ".cache"),
	}), nil
}

// searcherOrTextMatch is newSearcher for the hooks, which cannot stop over a missing home
// directory: without one, qmd's index cannot be found, so the search falls back to a text match.
func searcherOrTextMatch(manifest compartment.Manifest) search.Searcher {
	searcher, err := newSearcher(manifest)
	if err != nil {
		return search.New(search.Config{Name: manifest.Name, Vault: manifest.Vault})
	}
	return searcher
}
