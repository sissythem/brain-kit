package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// updateGolden rewrites the golden files from the hook's output instead of comparing with them,
// after a change to that output that is meant. Review the diff before committing it.
var updateGolden = flag.Bool("update", false, "rewrite testdata/golden from the session-start hook's output")

// goldenDir holds what the start hook prints for each scenario.
var goldenDir = filepath.Join("testdata", "golden")

// goldenScenario is one session start: the profile it runs with (empty for the default
// ~/.claude), what started it, and the folder it starts in, relative to the home folder.
type goldenScenario struct {
	name      string
	configDir string
	source    string
	folder    string
}

// goldenScenarios are ten session starts: a normal start, after /clear,
// after a compaction, pull-request mode, the project kind, loading by folder, an unset kind, the
// wrong profile, an unreachable vault and a folder outside every compartment.
var goldenScenarios = []goldenScenario{
	{name: "start-startup", configDir: ".claude-acme", source: "startup", folder: "code/acme/billing"},
	{name: "start-clear", configDir: ".claude-acme", source: "clear", folder: "code/acme/billing"},
	{name: "start-compact", configDir: ".claude-acme", source: "compact", folder: "code/acme/billing"},
	{name: "start-pr-pending", configDir: ".claude-reviewed", source: "startup", folder: "code/reviewed"},
	{name: "start-project-kind", configDir: ".claude-sidequest", source: "startup", folder: "code/sidequest"},
	{name: "start-loaded-by-folder", source: "startup", folder: "code/home"},
	{name: "start-kind-unset", configDir: ".claude-legacy", source: "startup", folder: "code/legacy"},
	{name: "start-wrong-profile", source: "startup", folder: "code/acme"},
	{name: "start-vault-missing", configDir: ".claude-offline", source: "startup", folder: "code/offline"},
	{name: "start-outside-compartments", source: "startup", folder: "elsewhere"},
}

// TestSessionStartMatchesGoldenFiles runs the real binary's start hook for each scenario and
// compares what it prints, with the home folder written as ~, to tests/golden byte for byte.
// Every session starts from this context, so a change to it must be one that was meant. Run with
// -update, or BRAIN_UPDATE_GOLDEN=1, to rewrite the files.
func TestSessionStartMatchesGoldenFiles(t *testing.T) {
	home := newGoldenHome(t)
	createGoldenCompartments(t, home)
	update := *updateGolden || os.Getenv("BRAIN_UPDATE_GOLDEN") != ""

	for _, scenario := range goldenScenarios {
		t.Run(scenario.name, func(t *testing.T) {
			golden := filepath.Join(goldenDir, scenario.name+".md")

			got := runStartHook(t, home, scenario)

			if update {
				require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
				return
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}

// newGoldenHome is an empty home folder. Symlinks in its path are resolved first (macOS keeps
// temporary folders under /var, a link to /private/var), so it is written the same way wherever
// it appears in the output.
func newGoldenHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(home, "elsewhere"), 0o700))
	return home
}

// createGoldenCompartments makes one compartment per scenario. The content is invented; each related-notes search matches one note at most, because the order of
// several matches is not defined.
func createGoldenCompartments(t *testing.T, home string) {
	t.Helper()
	newGoldenCompartment(t, home, "acme", "--kind", "work")
	fillAcmeVault(t, home)
	newGoldenCompartment(t, home, "reviewed", "--kind", "work", "--sync", "pr")
	runIn(t, home, "git", "-C", filepath.Join(home, "brains", "reviewed", "vault"), "branch", "brain/session-20261201-120000")
	newGoldenCompartment(t, home, "sidequest", "--kind", "project")
	newGoldenCompartment(t, home, "home", "--kind", "personal", "--default-profile", "load")
	newGoldenCompartment(t, home, "legacy", "--kind", "work")
	removeKind(t, filepath.Join(home, ".claude-legacy", "brain.toml"))
	newGoldenCompartment(t, home, "offline", "--kind", "work")
	require.NoError(t, os.RemoveAll(filepath.Join(home, "brains", "offline", "vault", "00-home")))
}

func newGoldenCompartment(t *testing.T, home, name string, args ...string) {
	t.Helper()
	codeRoot := filepath.Join(home, "code", name)
	require.NoError(t, os.MkdirAll(codeRoot, 0o700))
	runIn(t, home, "brain", append([]string{"new", name, "--code-root", codeRoot}, args...)...)
}

// removeKind takes the kind out of a manifest, as in one written before kinds existed.
func removeKind(t *testing.T, manifest string) {
	t.Helper()
	content, err := os.ReadFile(manifest)
	require.NoError(t, err)
	content = regexp.MustCompile(`(?m)^kind = .*\n`).ReplaceAll(content, nil)
	require.NoError(t, os.WriteFile(manifest, content, 0o600))
}

func fillAcmeVault(t *testing.T, home string) {
	t.Helper()
	vault := filepath.Join(home, "brains", "acme", "vault")
	sessions := filepath.Join(vault, "sessions", "2026", "12")
	require.NoError(t, os.MkdirAll(filepath.Join(home, "code", "acme", "billing"), 0o700))
	require.NoError(t, os.MkdirAll(sessions, 0o700))
	writeGoldenFile(t, filepath.Join(vault, "00-home", "top-of-mind.md"), `# Top of mind

## Today

- [/] Add retry backoff to the invoice exporter (goal: exports stop failing at month end)
- [ ] Review the ledger schema change

## This week

- Exports stop failing at month end
`)
	ledger := filepath.Join(sessions, "2026-12-03-ledger.md")
	writeGoldenFile(t, ledger, `---
date: 2026-12-03
session_id: s-0
project: ledger
---

# Ledger schema reviewed
`)
	retry := filepath.Join(sessions, "2026-12-04-invoice-retry.md")
	writeGoldenFile(t, retry, `---
date: 2026-12-04
session_id: s-1
project: billing
---

# Retry backoff drafted, tests failing on the clock stub

## State and next step
- Two tests fail because the exporter reads the real clock. Next: inject the clock.
`)
	// The note changed last is not the one whose name sorts last, so /clear and startup differ.
	setModTime(t, retry, time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local))
	setModTime(t, ledger, time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local))
}

func writeGoldenFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func setModTime(t *testing.T, path string, at time.Time) {
	t.Helper()
	require.NoError(t, os.Chtimes(path, at, at))
}

// runStartHook runs `brain hook session-start` for one scenario and returns its output as the
// golden files hold it: the home folder written as ~, and exactly one final newline.
func runStartHook(t *testing.T, home string, scenario goldenScenario) string {
	t.Helper()
	configDir := ""
	if scenario.configDir != "" {
		configDir = filepath.Join(home, scenario.configDir)
	}
	input := `{"session_id":"s-1","cwd":"` + filepath.Join(home, scenario.folder) + `","source":"` + scenario.source + `"}`
	cmd := exec.Command("brain", "hook", "session-start")
	cmd.Env = append(goldenEnv(home), "CLAUDE_CONFIG_DIR="+configDir)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	require.NoError(t, err)
	output := strings.ReplaceAll(string(out), home, "~")
	return strings.TrimRight(output, "\n") + "\n"
}

// runIn runs a command in the throwaway home's environment and fails the test if it fails.
func runIn(t *testing.T, home, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = goldenEnv(home)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), "%s %v: %s", name, args, stderr.String())
}

// goldenEnv is the whole environment of every command these tests run, built from nothing so
// that no setting of the user's (a profile, a home folder, git configuration) reaches brain. PATH
// is kept: testscript has put the brain binary first on it.
func goldenEnv(home string) []string {
	stubs, _ := filepath.Abs(filepath.Join("testdata", "stubs"))
	return []string{
		"HOME=" + home,
		"PATH=" + stubs + string(filepath.ListSeparator) + os.Getenv("PATH"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"BRAIN_QMD=",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t",
		"GIT_AUTHOR_EMAIL=t@example.org",
		"GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@example.org",
	}
}
