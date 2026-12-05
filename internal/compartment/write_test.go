package compartment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func acme(configDir string) Manifest {
	return Manifest{
		Name: "acme", Vault: "/home/you/brains/acme/vault", Kind: KindWork,
		CodeRoots: []string{"/home/you/code/acme", "/mnt/code/acme"}, TmuxPrefix: "a-", ConfigDir: configDir,
	}
}

func TestCreateWritesBrainTOML(t *testing.T) {
	configDir := t.TempDir()

	require.NoError(t, Create(acme(configDir)))

	manifest, err := Load(configDir)
	require.NoError(t, err)
	want := acme(configDir)
	want.Sync, want.DefaultProfile = SyncPush, ProfileWarn
	assert.Equal(t, want, manifest)
	content, err := os.ReadFile(filepath.Join(configDir, manifestName))
	require.NoError(t, err)
	assert.Contains(t, string(content), `code_roots = ["/home/you/code/acme", "/mnt/code/acme"]`)
}

func TestCreateRefusesWhatWouldBreakTheManifest(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Manifest)
		wantErr string
	}{
		{"no kind", func(m *Manifest) { m.Kind = KindUnset }, "a new compartment needs --kind"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configDir := t.TempDir()
			m := acme(configDir)
			tt.change(&m)

			err := Create(m)

			assert.ErrorContains(t, err, tt.wantErr)
			assert.NoFileExists(t, filepath.Join(configDir, manifestName))
		})
	}
}

func TestCreateRefusesToOverwriteAManifest(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, Create(acme(configDir)))

	assert.Error(t, Create(acme(configDir)))
}

func TestSetKindChangesOnlyTheKind(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, Create(acme(configDir)))

	require.NoError(t, SetKind(configDir, KindPersonal))

	manifest, err := Load(configDir)
	require.NoError(t, err)
	want := acme(configDir)
	want.Kind, want.Sync, want.DefaultProfile = KindPersonal, SyncPush, ProfileWarn
	assert.Equal(t, want, manifest)
	content, err := os.ReadFile(filepath.Join(configDir, manifestName))
	require.NoError(t, err)
	assert.Contains(t, string(content), "# work | project | personal: decides the skills", "comments are kept")
}

func TestAddCodeRootsKeepsTheExistingOnesFirst(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, Create(acme(configDir)))

	require.NoError(t, AddCodeRoots(configDir, []string{"/mnt/code/acme", "/srv/acme"}))

	manifest, err := Load(configDir)
	require.NoError(t, err)
	assert.Equal(t, []string{"/home/you/code/acme", "/mnt/code/acme", "/srv/acme"}, manifest.CodeRoots)
}

// brain.toml escapes what it holds, so paths with characters a shell would treat specially are
// kept exactly as given.
func TestCreateKeepsPathsWithAnyCharacters(t *testing.T) {
	configDir := t.TempDir()
	m := acme(configDir)
	m.Vault = `/home/you/notes "work" $HOME`
	m.CodeRoots = []string{"/a:b", `C:\code\acme`}

	require.NoError(t, Create(m))

	manifest, err := Load(configDir)
	require.NoError(t, err)
	assert.Equal(t, m.Vault, manifest.Vault)
	assert.Equal(t, m.CodeRoots, manifest.CodeRoots)
}
