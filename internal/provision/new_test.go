package provision

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/search"
)

// newSetupFor is a Setup for a fresh home, with the repository's own skills and templates.
func newSetupFor(t *testing.T) (Setup, *bytes.Buffer) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "t")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "t@example.org")
	}
	assetsRoot, err := filepath.Abs("../..")
	require.NoError(t, err)
	home := t.TempDir()
	var out bytes.Buffer
	return Setup{
		Home: home, Finder: compartment.NewFinder(home, filepath.Join(home, ".claude")),
		Binary: "/home/you/brain-kit/.build/brain", AssetsRoot: assetsRoot,
		NewSearcher: func(m compartment.Manifest) search.Searcher {
			return search.New(search.Config{Name: m.Name, Vault: m.Vault})
		},
		Out: &out, Warnings: &bytes.Buffer{},
	}, &out
}

func TestNewCreatesACompartment(t *testing.T) {
	setup, out := newSetupFor(t)
	codeRoot := filepath.Join(setup.Home, "code", "acme")
	require.NoError(t, os.MkdirAll(codeRoot, 0o755))
	t.Setenv("PATH", "/usr/bin:/bin") // git, but no direnv

	err := New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindWork, CodeRoots: []string{codeRoot}}, setup)

	require.NoError(t, err)
	configDir, vault := filepath.Join(setup.Home, ".claude-acme"), filepath.Join(setup.Home, "brains", "acme", "vault")
	manifest, err := compartment.Load(configDir)
	require.NoError(t, err)
	assert.Equal(t, compartment.KindWork, manifest.Kind)
	assert.Equal(t, "a-", manifest.TmuxPrefix)
	assert.FileExists(t, filepath.Join(vault, "00-home", "top-of-mind.md"))
	assert.DirExists(t, filepath.Join(vault, "inbox"))
	assert.DirExists(t, filepath.Join(vault, "outbox"))
	log, err := exec.Command("git", "-C", vault, "log", "--format=%s").Output()
	require.NoError(t, err)
	assert.Equal(t, "chore: create acme vault\n", string(log))
	assert.FileExists(t, filepath.Join(configDir, "skills", "brain-standup", "SKILL.md"))
	assert.NoFileExists(t, filepath.Join(configDir, "skills", "brain-pm-tech-lead", "SKILL.md"))
	assert.Contains(t, readInstructions(t, configDir), "## Brain")
	assert.Equal(t, []string{`"/home/you/brain-kit/.build/brain" hook session-start`}, commands(t, configDir, "SessionStart"))
	assert.FileExists(t, filepath.Join(codeRoot, ".envrc"))
	info, err := os.Stat(configDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	assert.Equal(t, "compartment acme ready\n  config dir: "+configDir+"\n  vault:      "+vault+"\n", out.String())
}

func TestNewAgainChangesOnlyWhatIsGiven(t *testing.T) {
	setup, _ := newSetupFor(t)
	require.NoError(t, New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindWork, Sync: compartment.SyncPR}, setup))
	configDir := filepath.Join(setup.Home, ".claude-acme")

	err := New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindPersonal}, setup)

	require.NoError(t, err)
	manifest, err := compartment.Load(configDir)
	require.NoError(t, err)
	assert.Equal(t, compartment.KindPersonal, manifest.Kind)
	assert.Equal(t, compartment.SyncPR, manifest.Sync, "a setting not given is kept")
	assert.Equal(t, 1, strings.Count(readInstructions(t, configDir), "## Brain"))
	assert.Len(t, commands(t, configDir, "SessionStart"), 1)
	assert.NoFileExists(t, filepath.Join(configDir, "skills", "brain-standup", "SKILL.md"), "work-only skill unlinked")
	assert.FileExists(t, filepath.Join(configDir, "skills", "brain-pm-tech-lead", "SKILL.md"))
}

func TestNewWithAClonedVaultKeepsItsNotesAndHistory(t *testing.T) {
	setup, _ := newSetupFor(t)
	vault := filepath.Join(setup.Home, "brains", "acme", "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(vault, "00-home"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(vault, "00-home", "top-of-mind.md"), []byte("# Mine\n"), 0o644))
	require.NoError(t, exec.Command("git", "-C", vault, "init", "-q").Run())

	err := New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindWork}, setup)

	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(vault, "00-home", "top-of-mind.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Mine\n", string(content))
	assert.FileExists(t, filepath.Join(vault, "00-home", "backlog.md"), "missing template files are added")
	assert.Error(t, exec.Command("git", "-C", vault, "rev-parse", "HEAD").Run(), "no commit made in a cloned vault")
}

func TestNewRefusesBeforeWritingAnything(t *testing.T) {
	tests := []struct {
		name    string
		opts    NewOptions
		wantErr string
	}{
		{"no kind", NewOptions{Name: "acme"}, "a new compartment needs --kind"},
		{"bad name", NewOptions{Name: "Acme", Kind: compartment.KindWork}, "name must be lower-case letters"},
		{"config dir .envrc cannot hold", NewOptions{Name: "acme", Kind: compartment.KindWork, ConfigDir: "/tmp/$x"}, "--config-dir must not contain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup, _ := newSetupFor(t)

			err := New(context.Background(), tt.opts, setup)

			assert.ErrorContains(t, err, tt.wantErr)
			entries, readErr := os.ReadDir(setup.Home)
			require.NoError(t, readErr)
			assert.Empty(t, entries)
		})
	}
}

func TestNewRefusesATmuxPrefixInUse(t *testing.T) {
	setup, _ := newSetupFor(t)
	require.NoError(t, New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindWork}, setup))

	err := New(context.Background(), NewOptions{Name: "art", Kind: compartment.KindPersonal}, setup)

	assert.EqualError(t, err, "tmux prefix 'a-' overlaps 'a-' of compartment 'acme'; choose another with --tmux-prefix")
	assert.NoDirExists(t, filepath.Join(setup.Home, ".claude-art"))
	assert.NoError(t, New(context.Background(), NewOptions{Name: "art", Kind: compartment.KindPersonal, TmuxPrefix: "r-"}, setup))
}
