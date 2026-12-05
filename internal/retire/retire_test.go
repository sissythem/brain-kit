package retire

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// testHome is a home folder in t.TempDir() holding one compartment, acme, laid out as `brain new`
// lays it out: a config directory, a vault under ~/brains/acme and a code root with brain-kit's
// .envrc. tmux is a stub, so no test can close a real session.
type testHome struct {
	home        string
	engine      string
	tmuxSession string
	tmuxKilled  string
}

func newTestHome(t *testing.T) testHome {
	t.Helper()
	root := t.TempDir()
	h := testHome{home: filepath.Join(root, "home"), engine: filepath.Join(root, "brain-kit")}
	writeFile(t, filepath.Join(h.home, ".claude-acme", "brain.toml"), "name = \"acme\"\n")
	writeFile(t, filepath.Join(h.home, "brains", "acme", "vault", "00-home", "index.md"), "# acme\n")
	writeFile(t, filepath.Join(h.home, "code", "acme", ".envrc"), compartment.EnvrcMarker+"\nexport X=1\n")
	writeFile(t, filepath.Join(h.engine, "bin", "brain"), "")
	h.tmuxSession, h.tmuxKilled = stubTmux(t, "")
	return h
}

func (h testHome) surroundings() Surroundings {
	return Surroundings{
		Home:       h.home,
		CacheDir:   filepath.Join(h.home, ".cache"),
		ConfigHome: filepath.Join(h.home, ".config"),
		Engine:     []string{h.engine},
	}
}

func (h testHome) manifest() compartment.Manifest {
	return compartment.Manifest{
		Name:        "acme",
		Vault:       filepath.Join(h.home, "brains", "acme", "vault"),
		CodeRoots:   []string{filepath.Join(h.home, "code", "acme")},
		TmuxPrefix:  "a-",
		Credentials: []string{"acme GitHub token", "~/.ssh/id_acme"},
		ConfigDir:   filepath.Join(h.home, ".claude-acme"),
	}
}

// stubTmux puts a tmux on PATH that lists the given sessions, one per line, and records the target
// of each kill-session in a file. It returns the sessions file and the record of kills.
func stubTmux(t *testing.T, sessions string) (sessionsFile, killed string) {
	t.Helper()
	dir := t.TempDir()
	sessionsFile, killed = filepath.Join(dir, "sessions"), filepath.Join(dir, "killed")
	script := `#!/bin/sh
case "$1" in
  list-sessions) cat "` + sessionsFile + `" ;;
  kill-session) printf '%s\n' "$3" >>"` + killed + `" ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o700))
	require.NoError(t, os.WriteFile(sessionsFile, []byte(sessions), 0o600))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return sessionsFile, killed
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// moveToLink moves a folder elsewhere and leaves a symlink to it in its place, as a user does who
// keeps a compartment on another partition.
func moveToLink(t *testing.T, path, elsewhere string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(elsewhere), 0o755))
	require.NoError(t, os.Rename(path, elsewhere))
	require.NoError(t, os.Symlink(elsewhere, path))
}

func execute(t *testing.T, plan Plan) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, plan.Execute(context.Background(), &out, &out))
	return out.String()
}

func TestNewPlanRefusesProtectedPaths(t *testing.T) {
	tests := map[string]struct {
		// arrange changes acme's manifest or home folder so that retiring it would reach a
		// protected path.
		arrange func(t *testing.T, h testHome, m *compartment.Manifest)
		wantErr string
	}{
		"the root folder as the vault": {
			arrange: func(_ *testing.T, _ testHome, m *compartment.Manifest) { m.Vault = "/" },
			wantErr: "protected path /",
		},
		"the home folder as the vault": {
			arrange: func(_ *testing.T, h testHome, m *compartment.Manifest) { m.Vault = h.home },
			wantErr: "protected path",
		},
		"the default config dir as the config dir": {
			arrange: func(t *testing.T, h testHome, m *compartment.Manifest) {
				m.ConfigDir = filepath.Join(h.home, ".claude")
				require.NoError(t, os.MkdirAll(m.ConfigDir, 0o755))
			},
			wantErr: "protected path",
		},
		"the engine as the vault": {
			arrange: func(_ *testing.T, h testHome, m *compartment.Manifest) { m.Vault = h.engine },
			wantErr: "protected path",
		},
		"a folder that holds the home folder": {
			arrange: func(_ *testing.T, h testHome, m *compartment.Manifest) { m.Vault = filepath.Dir(h.home) },
			wantErr: "which holds protected path",
		},
		"a vault folder linked to the home folder": {
			arrange: func(t *testing.T, h testHome, m *compartment.Manifest) {
				vaultHome := filepath.Dir(m.Vault)
				require.NoError(t, os.RemoveAll(vaultHome))
				require.NoError(t, os.Symlink(h.home, vaultHome))
			},
			wantErr: "protected path",
		},
		"a config dir linked to the engine": {
			arrange: func(t *testing.T, h testHome, m *compartment.Manifest) {
				require.NoError(t, os.RemoveAll(m.ConfigDir))
				require.NoError(t, os.Symlink(h.engine, m.ConfigDir))
			},
			wantErr: "protected path",
		},
		"a config dir linked to the default config dir": {
			arrange: func(t *testing.T, h testHome, m *compartment.Manifest) {
				require.NoError(t, os.MkdirAll(filepath.Join(h.home, ".claude"), 0o755))
				require.NoError(t, os.RemoveAll(m.ConfigDir))
				require.NoError(t, os.Symlink(filepath.Join(h.home, ".claude"), m.ConfigDir))
			},
			wantErr: "protected path",
		},
		"a relative vault path": {
			arrange: func(_ *testing.T, _ testHome, m *compartment.Manifest) { m.Vault = "brains/acme/vault" },
			wantErr: "not an absolute path",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			h := newTestHome(t)
			m := h.manifest()
			tt.arrange(t, h, &m)

			_, err := NewPlan(m, h.surroundings())

			require.Error(t, err)
			assert.Contains(t, err.Error(), "refusing to retire 'acme'")
			assert.Contains(t, err.Error(), tt.wantErr)
			assert.DirExists(t, h.home)
			assert.DirExists(t, h.engine)
		})
	}
}

func TestPrintListsWhatWouldBeDeletedAndDeletesNothing(t *testing.T) {
	h := newTestHome(t)
	_, killed := stubTmux(t, "a-billing\n")
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)
	var out bytes.Buffer

	err = plan.Print(&out)

	require.NoError(t, err)
	assert.Equal(t, "Retiring compartment acme would delete:\n"+
		"  "+filepath.Join(h.home, ".claude-acme")+"\n"+
		"  "+filepath.Join(h.home, "brains", "acme")+"\n"+
		"  "+filepath.Join(h.home, "code", "acme", ".envrc")+"\n"+
		"  tmux sessions named a-*\n", out.String())
	assert.DirExists(t, filepath.Join(h.home, ".claude-acme"))
	assert.DirExists(t, filepath.Join(h.home, "brains", "acme", "vault"))
	assert.FileExists(t, filepath.Join(h.home, "code", "acme", ".envrc"))
	assert.NoFileExists(t, killed)
}

func TestPrintShowsWhereALinkPoints(t *testing.T) {
	h := newTestHome(t)
	elsewhere := filepath.Join(filepath.Dir(h.home), "partition", "config")
	moveToLink(t, filepath.Join(h.home, ".claude-acme"), elsewhere)
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)
	var out bytes.Buffer

	require.NoError(t, plan.Print(&out))

	resolved, err := filepath.EvalSymlinks(elsewhere)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "  "+filepath.Join(h.home, ".claude-acme")+" -> "+resolved+" (link and target)\n")
}

func TestExecuteDeletesTheCompartment(t *testing.T) {
	h := newTestHome(t)
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	assert.NoDirExists(t, filepath.Join(h.home, ".claude-acme"))
	assert.NoDirExists(t, filepath.Join(h.home, "brains", "acme"))
	assert.NoFileExists(t, filepath.Join(h.home, "code", "acme", ".envrc"))
	assert.DirExists(t, filepath.Join(h.home, "code", "acme"))
	assert.DirExists(t, filepath.Join(h.home, "brains"))
}

func TestExecuteDeletesLinkedFoldersAndTheirTargets(t *testing.T) {
	h := newTestHome(t)
	partition := filepath.Join(filepath.Dir(h.home), "partition")
	moveToLink(t, filepath.Join(h.home, ".claude-acme"), filepath.Join(partition, "config"))
	moveToLink(t, filepath.Join(h.home, "brains", "acme"), filepath.Join(partition, "brain"))
	writeFile(t, filepath.Join(h.home, ".claude-side", "brain.toml"), "name = \"side\"\n")
	writeFile(t, filepath.Join(h.home, "brains", "side", "vault", "index.md"), "# side\n")
	writeFile(t, filepath.Join(partition, "keep", "note.md"), "kept\n")
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	assert.NoFileExists(t, filepath.Join(h.home, ".claude-acme"), "config link removed")
	assert.NoDirExists(t, filepath.Join(partition, "config"), "config target removed")
	assert.NoFileExists(t, filepath.Join(h.home, "brains", "acme"), "vault link removed")
	assert.NoDirExists(t, filepath.Join(partition, "brain"), "vault target removed")
	assert.FileExists(t, filepath.Join(h.home, ".claude-side", "brain.toml"), "sibling config kept")
	assert.FileExists(t, filepath.Join(h.home, "brains", "side", "vault", "index.md"), "sibling vault kept")
	assert.FileExists(t, filepath.Join(partition, "keep", "note.md"), "rest of the partition kept")
}

func TestExecuteDeletesOnlyBrainKitsEnvrcFiles(t *testing.T) {
	h := newTestHome(t)
	m := h.manifest()
	own := filepath.Join(h.home, "code", "own")
	writeFile(t, filepath.Join(own, ".envrc"), "export MINE=1\n")
	missing := filepath.Join(h.home, "code", "missing")
	m.CodeRoots = append(m.CodeRoots, own, missing)
	plan, err := NewPlan(m, h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	assert.NoFileExists(t, filepath.Join(h.home, "code", "acme", ".envrc"))
	assert.FileExists(t, filepath.Join(own, ".envrc"))
}

func TestNewPlanClaimsTheVaultHomeOnlyForTheDefaultLayout(t *testing.T) {
	tests := map[string]struct {
		vault       func(home string) string
		wantDeleted func(home string) string
		wantKept    func(home string) string
	}{
		"default layout claims ~/brains/<name>": {
			vault:       func(home string) string { return filepath.Join(home, "brains", "acme", "vault") },
			wantDeleted: func(home string) string { return filepath.Join(home, "brains", "acme") },
			wantKept:    func(home string) string { return filepath.Join(home, "brains") },
		},
		"a vault elsewhere claims only itself": {
			vault:       func(home string) string { return filepath.Join(home, "code", "acme-notes", "vault") },
			wantDeleted: func(home string) string { return filepath.Join(home, "code", "acme-notes", "vault") },
			wantKept:    func(home string) string { return filepath.Join(home, "code", "acme-notes", "README.md") },
		},
		"a vault under another compartment's folder claims only itself": {
			vault:       func(home string) string { return filepath.Join(home, "brains", "other", "vault") },
			wantDeleted: func(home string) string { return filepath.Join(home, "brains", "other", "vault") },
			wantKept:    func(home string) string { return filepath.Join(home, "brains", "other", "README.md") },
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			h := newTestHome(t)
			m := h.manifest()
			m.Vault = tt.vault(h.home)
			writeFile(t, filepath.Join(m.Vault, "index.md"), "# notes\n")
			writeFile(t, filepath.Join(filepath.Dir(m.Vault), "README.md"), "sibling\n")
			plan, err := NewPlan(m, h.surroundings())
			require.NoError(t, err)

			execute(t, plan)

			assert.NoFileExists(t, tt.wantDeleted(h.home))
			assert.NoDirExists(t, tt.wantDeleted(h.home))
			_, err = os.Stat(tt.wantKept(h.home))
			assert.NoError(t, err)
		})
	}
}

func TestExecuteRemovesTheSearchIndexAndItsConfig(t *testing.T) {
	h := newTestHome(t)
	s := h.surroundings()
	indexDir, configDir := filepath.Join(s.CacheDir, "qmd"), filepath.Join(s.ConfigHome, "qmd")
	for _, name := range []string{"acme.sqlite", "acme.sqlite-shm", "acme.sqlite-wal", "side.sqlite"} {
		writeFile(t, filepath.Join(indexDir, name), "")
	}
	for _, name := range []string{"acme.yml", "acme.yml.bak", "side.yml"} {
		writeFile(t, filepath.Join(configDir, name), "")
	}
	plan, err := NewPlan(h.manifest(), s)
	require.NoError(t, err)

	execute(t, plan)

	for _, name := range []string{"acme.sqlite", "acme.sqlite-shm", "acme.sqlite-wal"} {
		assert.NoFileExists(t, filepath.Join(indexDir, name))
	}
	for _, name := range []string{"acme.yml", "acme.yml.bak"} {
		assert.NoFileExists(t, filepath.Join(configDir, name))
	}
	assert.FileExists(t, filepath.Join(indexDir, "side.sqlite"))
	assert.FileExists(t, filepath.Join(configDir, "side.yml"))
}

func TestExecuteClosesTheCompartmentsTmuxSessions(t *testing.T) {
	h := newTestHome(t)
	_, killed := stubTmux(t, "a-billing\n🔔 a-parser\nb-other\nxa-billing\n🔔 b-waiting\n")
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	content, err := os.ReadFile(killed)
	require.NoError(t, err)
	assert.Equal(t, "=a-billing\n=🔔 a-parser\n", string(content))
}

func TestExecuteWithoutATmuxPrefixClosesNoSession(t *testing.T) {
	h := newTestHome(t)
	_, killed := stubTmux(t, "a-billing\nb-other\n")
	m := h.manifest()
	m.TmuxPrefix = ""
	plan, err := NewPlan(m, h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	assert.NoFileExists(t, killed)
	assert.NoDirExists(t, filepath.Join(h.home, ".claude-acme"))
}

func TestExecuteWithoutTmuxStillDeletes(t *testing.T) {
	h := newTestHome(t)
	t.Setenv("PATH", t.TempDir())
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)

	execute(t, plan)

	assert.NoDirExists(t, filepath.Join(h.home, ".claude-acme"))
}

func TestExecutePrintsTheCredentialsChecklist(t *testing.T) {
	h := newTestHome(t)
	plan, err := NewPlan(h.manifest(), h.surroundings())
	require.NoError(t, err)

	out := execute(t, plan)

	assert.Equal(t, "\nCompartment acme deleted. Still to do by hand:\n"+
		"  - remove any remote or backup copy of the vault\n"+
		"  - revoke: acme GitHub token\n"+
		"  - revoke: ~/.ssh/id_acme\n", out)
}

func TestExecuteWithoutCredentialsPrintsOnlyTheVaultReminder(t *testing.T) {
	h := newTestHome(t)
	m := h.manifest()
	m.Credentials = nil
	plan, err := NewPlan(m, h.surroundings())
	require.NoError(t, err)

	out := execute(t, plan)

	assert.False(t, strings.Contains(out, "revoke"))
	assert.Contains(t, out, "  - remove any remote or backup copy of the vault\n")
}
