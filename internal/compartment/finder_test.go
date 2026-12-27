package compartment

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addCompartment writes a manifest for name under home, with one code root and the given default
// profile, and returns its config directory.
func addCompartment(t *testing.T, home, name string, profile DefaultProfile) string {
	t.Helper()
	configDir := filepath.Join(home, ".claude-"+name)
	codeRoot := filepath.Join(home, "code", name)
	vault := filepath.Join(home, "brains", name, "vault")
	for _, dir := range []string{configDir, codeRoot, vault} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}
	content := fmt.Sprintf("name = %q\nvault = %q\nkind = \"work\"\ncode_roots = [%q]\ndefault_profile = %q\n",
		name, vault, codeRoot, profile)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, manifestName), []byte(content), 0o600))
	return configDir
}

// defaultProfile is a home's ~/.claude, which has no manifest unless a test writes one.
func defaultProfile(home string) string {
	return filepath.Join(home, ".claude")
}

func TestAllFindsCompartmentsSortedByConfigDir(t *testing.T) {
	home := t.TempDir()
	addCompartment(t, home, "zeta", ProfileWarn)
	addCompartment(t, home, "acme", ProfileWarn)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude-not-a-compartment"), 0o700))

	manifests, err := NewFinder(home, defaultProfile(home)).All()

	require.NoError(t, err)
	require.Len(t, manifests, 2)
	assert.Equal(t, "acme", manifests[0].Name)
	assert.Equal(t, "zeta", manifests[1].Name)
}

func TestAllReportsAManifestItCannotRead(t *testing.T) {
	home := t.TempDir()
	configDir := addCompartment(t, home, "acme", ProfileWarn)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, manifestName), []byte("name = \"acme\"\nvault = \"/v\"\nkind = \"wrok\"\n"), 0o600))

	_, err := NewFinder(home, defaultProfile(home)).All()

	assert.ErrorContains(t, err, `unknown kind "wrok"`)
}

func TestSessionUsesTheProfilesOwnManifest(t *testing.T) {
	home := t.TempDir()
	configDir := addCompartment(t, home, "acme", ProfileWarn)

	session, err := NewFinder(home, configDir).Session(t.TempDir())

	require.NoError(t, err)
	assert.Equal(t, "acme", session.Name)
	assert.Equal(t, LoadedByProfile, session.LoadedBy)
}

func TestSessionFindsTheFoldersCompartment(t *testing.T) {
	tests := []struct {
		name   string
		folder func(home string) string
	}{
		{"code root", func(home string) string { return filepath.Join(home, "code", "acme") }},
		{"folder inside the code root", func(home string) string { return filepath.Join(home, "code", "acme", "api") }},
		{"vault", func(home string) string { return filepath.Join(home, "brains", "acme", "vault") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			addCompartment(t, home, "acme", ProfileLoad)
			folder := tt.folder(home)
			require.NoError(t, os.MkdirAll(folder, 0o700))

			session, err := NewFinder(home, defaultProfile(home)).Session(folder)

			require.NoError(t, err)
			assert.Equal(t, "acme", session.Name)
			assert.Equal(t, LoadedByFolder, session.LoadedBy)
		})
	}
}

func TestSessionPrefersTheDeepestFolder(t *testing.T) {
	home := t.TempDir()
	acme := addCompartment(t, home, "acme", ProfileLoad)
	addCompartment(t, home, "zeta", ProfileLoad)
	require.NoError(t, AddCodeRoots(acme, []string{home}))
	tests := []struct {
		name, folder, want string
	}{
		{"home", home, "acme"},
		{"folder no other compartment claims", filepath.Join(home, "code", "other"), "acme"},
		{"nested code root", filepath.Join(home, "code", "zeta"), "zeta"},
		{"inside the nested code root", filepath.Join(home, "code", "zeta", "api"), "zeta"},
		{"nested vault", filepath.Join(home, "brains", "zeta", "vault"), "zeta"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, os.MkdirAll(tt.folder, 0o700))

			session, err := NewFinder(home, defaultProfile(home)).Session(tt.folder)

			require.NoError(t, err)
			assert.Equal(t, tt.want, session.Name)
		})
	}
}

func TestSessionFollowsSymlinksToTheCodeRoot(t *testing.T) {
	home := t.TempDir()
	addCompartment(t, home, "acme", ProfileLoad)
	link := filepath.Join(home, "shortcut")
	require.NoError(t, os.Symlink(filepath.Join(home, "code", "acme"), link))

	session, err := NewFinder(home, defaultProfile(home)).Session(link)

	require.NoError(t, err)
	assert.Equal(t, "acme", session.Name)
}

func TestSessionRefusesAGuardedFolder(t *testing.T) {
	home := t.TempDir()
	addCompartment(t, home, "acme", ProfileWarn)

	_, err := NewFinder(home, defaultProfile(home)).Session(filepath.Join(home, "code", "acme"))

	var guarded *GuardedError
	require.ErrorAs(t, err, &guarded)
	assert.Equal(t, "acme", guarded.Name)
}

func TestSessionOutsideEveryCompartmentReturnsErrNoCompartment(t *testing.T) {
	home := t.TempDir()
	addCompartment(t, home, "acme", ProfileLoad)
	sibling := filepath.Join(home, "code", "acme-old")
	require.NoError(t, os.MkdirAll(sibling, 0o700))

	_, err := NewFinder(home, defaultProfile(home)).Session(sibling)

	assert.ErrorIs(t, err, ErrNoCompartment)
}

func TestByNameFindsTheCompartment(t *testing.T) {
	home := t.TempDir()
	configDir := addCompartment(t, home, "acme", ProfileWarn)
	addCompartment(t, home, "zeta", ProfileWarn)

	manifest, err := NewFinder(home, defaultProfile(home)).ByName("acme")

	require.NoError(t, err)
	assert.Equal(t, configDir, manifest.ConfigDir)
}

func TestByNameWithAnUnknownNameSaysSo(t *testing.T) {
	home := t.TempDir()
	addCompartment(t, home, "acme", ProfileWarn)

	_, err := NewFinder(home, defaultProfile(home)).ByName("nobody")

	assert.EqualError(t, err, "no compartment named 'nobody'")
}
