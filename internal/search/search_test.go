package search

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeNote writes a note at a path relative to the vault and returns its full path.
func writeNote(t *testing.T, vault, relative, content string) string {
	t.Helper()
	path := filepath.Join(vault, relative)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// stubQMD writes a qmd that records its arguments in a file and prints "qmd results", and returns
// its path and the file it records to.
func stubQMD(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	path := filepath.Join(dir, "qmd")
	script := "#!/bin/sh\necho \"$*\" >>" + calls + "\necho 'qmd results'\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700))
	return path, calls
}

// withIndex creates the qmd index file for the compartment acme under cacheDir.
func withIndex(t *testing.T, cacheDir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(cacheDir, "qmd"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(cacheDir, "qmd", "acme.sqlite"), nil, 0o600))
}

func TestSearchWithoutIndexListsNotesThatContainTheQuery(t *testing.T) {
	vault := t.TempDir()
	retry := writeNote(t, vault, "knowledge/retry.md", "How the exporter RETRIES failed invoices")
	writeNote(t, vault, "knowledge/ledger.md", "The ledger schema")
	writeNote(t, vault, "knowledge/retry.txt", "retries, but not a note")
	var out bytes.Buffer

	err := New(Config{Name: "acme", Vault: vault}).Search(context.Background(), &out, "retries", 5)

	require.NoError(t, err)
	assert.Equal(t, retry+"\n", out.String())
}

func TestSearchWithoutIndexStopsAtTheLimit(t *testing.T) {
	vault := t.TempDir()
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		writeNote(t, vault, name, "retry")
	}
	var out bytes.Buffer

	err := New(Config{Name: "acme", Vault: vault}).Search(context.Background(), &out, "retry", 2)

	require.NoError(t, err)
	assert.Len(t, strings.Split(strings.TrimSpace(out.String()), "\n"), 2)
}

func TestSearchWithIndexRunsQMD(t *testing.T) {
	qmd, calls := stubQMD(t)
	cacheDir := t.TempDir()
	withIndex(t, cacheDir)
	var out bytes.Buffer

	err := New(Config{Name: "acme", Vault: t.TempDir(), QMD: qmd, CacheDir: cacheDir}).Search(context.Background(), &out, "retry", 7)

	require.NoError(t, err)
	assert.Equal(t, "qmd results\n", out.String())
	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, "--index acme search retry -n 7 --format md --full-path\n", string(recorded))
}

func TestSearchWithQMDButNoIndexFallsBackToTextMatch(t *testing.T) {
	qmd, calls := stubQMD(t)
	vault := t.TempDir()
	note := writeNote(t, vault, "retry.md", "retry")
	var out bytes.Buffer

	err := New(Config{Name: "acme", Vault: vault, QMD: qmd, CacheDir: t.TempDir()}).Search(context.Background(), &out, "retry", 5)

	require.NoError(t, err)
	assert.Equal(t, note+"\n", out.String())
	assert.NoFileExists(t, calls)
}

func TestSearchProjectListsOnlyThatProjectsNotesNewestFirst(t *testing.T) {
	vault := t.TempDir()
	older := writeNote(t, vault, "sessions/2026-12-01-retry.md", "---\nproject: billing\n---\n# retry design\n")
	newer := writeNote(t, vault, "sessions/2026-12-04-retry.md", "---\nproject: billing\n---\n# retry tests\n")
	writeNote(t, vault, "sessions/2026-12-03-retry.md", "---\nproject: search\n---\n# retry for search\n")
	writeNote(t, vault, "knowledge/retry.md", "# retry, no frontmatter\nproject: billing\n")
	var out bytes.Buffer

	err := New(Config{Name: "acme", Vault: vault}).SearchProject(&out, "billing", "retry", 5)

	require.NoError(t, err)
	assert.Equal(t, newer+"\n"+older+"\n", out.String())
}

func TestReindexWithoutIndexDoesNothing(t *testing.T) {
	qmd, calls := stubQMD(t)

	err := New(Config{Name: "acme", Vault: t.TempDir(), QMD: qmd, CacheDir: t.TempDir()}).Reindex(context.Background())

	require.NoError(t, err)
	assert.NoFileExists(t, calls)
}

func TestReindexWithIndexUpdatesIt(t *testing.T) {
	qmd, calls := stubQMD(t)
	cacheDir := t.TempDir()
	withIndex(t, cacheDir)

	err := New(Config{Name: "acme", Vault: t.TempDir(), QMD: qmd, CacheDir: cacheDir}).Reindex(context.Background())

	require.NoError(t, err)
	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, "--index acme update\n", string(recorded))
}

func TestRegisterCreatesTheIndexOnce(t *testing.T) {
	qmd, calls := stubQMD(t)
	vault, cacheDir := t.TempDir(), t.TempDir()
	s := New(Config{Name: "acme", Vault: vault, QMD: qmd, CacheDir: cacheDir})

	require.NoError(t, s.Register(context.Background()))
	withIndex(t, cacheDir)
	require.NoError(t, s.Register(context.Background()))

	recorded, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Equal(t, "--index acme collection add "+vault+" --name vault\n", string(recorded))
}

func TestRegisterWithoutQMDDoesNothing(t *testing.T) {
	assert.NoError(t, New(Config{Name: "acme", Vault: t.TempDir(), CacheDir: t.TempDir()}).Register(context.Background()))
}
