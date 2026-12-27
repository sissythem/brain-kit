package compartment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteTOMLRoundTripsEveryField(t *testing.T) {
	configDir := t.TempDir()
	// The values hold characters that need escaping or could pass for separators: quotes, dollar
	// signs, backslashes, colons in a code root and semicolons in a credential.
	written := Manifest{
		Name:           "acme",
		Vault:          `/home/you/brains/"acme"/vault`,
		Kind:           KindProject,
		CodeRoots:      []string{"/home/you/code/a:b", `C:\code\acme`},
		TmuxPrefix:     "$a-",
		Sync:           SyncPR,
		DefaultProfile: ProfileLoad,
		Credentials:    []string{"acme GitHub token; the old one", "~/.ssh/id_`acme`", "tab\there"},
		ConfigDir:      configDir,
	}

	require.NoError(t, writeTOML(written))
	loaded, err := Load(configDir)

	require.NoError(t, err)
	assert.Equal(t, written, loaded)
}

func TestWriteTOMLExplainsEachSetting(t *testing.T) {
	configDir := t.TempDir()

	require.NoError(t, writeTOML(Manifest{
		Name: "acme", Vault: "/home/you/brains/acme/vault", Kind: KindWork,
		CodeRoots: []string{"/home/you/code/acme"}, TmuxPrefix: "a-", Sync: SyncPush, DefaultProfile: ProfileWarn,
		Credentials: []string{"acme GitHub token"}, ConfigDir: configDir,
	}))

	content, err := os.ReadFile(filepath.Join(configDir, manifestName))
	require.NoError(t, err)
	assert.Equal(t, `# Compartment manifest. `+"`brain retire acme`"+` deletes what is listed here.
name = "acme"
# The compartment's vault: its notes, in their own git repository.
vault = "/home/you/brains/acme/vault"
# work | project | personal: decides the skills it gets and where its content may go.
kind = "work"
# Folders whose sessions belong to this compartment, besides the vault.
code_roots = ["/home/you/code/acme"]
# Start of the names of this compartment's tmux sessions; no other compartment's may overlap it.
tmux_prefix = "a-"
# How session ends reach the remote: push (commit to the branch), pr (one pull request per\n# session) or automerge (the same, merged at once).
sync = "push"
# load: sessions of a profile that is not a compartment (the desktop app, IDEs) that start in this
# compartment's folders load its brain; warn: they are only told to switch profile.
default_profile = "warn"
# Things to revoke by hand at retirement (tokens, SSH keys, cloud profiles).
credentials = ["acme GitHub token"]
`, string(content))
}

func TestWriteTOMLRefusesToOverwriteAManifest(t *testing.T) {
	configDir := t.TempDir()
	writeManifestIn(t, configDir, "name = \"other\"\nvault = \"/v\"\n")

	err := writeTOML(Manifest{Name: "acme", Vault: "/v", ConfigDir: configDir})

	assert.Error(t, err)
	manifest, err := Load(configDir)
	require.NoError(t, err)
	assert.Equal(t, "other", manifest.Name)
}

func TestLoadDefaultsSettingsATOMLManifestLeavesOut(t *testing.T) {
	configDir := t.TempDir()
	writeManifestIn(t, configDir, "name = \"acme\"\nvault = \"/v\"\n")

	manifest, err := Load(configDir)

	require.NoError(t, err)
	assert.Equal(t, Manifest{Name: "acme", Vault: "/v", Sync: SyncPush, DefaultProfile: ProfileWarn, ConfigDir: configDir}, manifest)
}

func TestLoadRefusesTOMLManifestsItCannotTrust(t *testing.T) {
	const required = "name = \"acme\"\nvault = \"/v\"\n"
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown kind", required + "kind = \"wrok\"\n", `unknown kind "wrok"`},
		{"unknown sync mode", required + "sync = \"pull\"\n", `unknown sync mode "pull"`},
		{"unknown default profile", required + "default_profile = \"always\"\n", `unknown default profile "always"`},
		{"unknown settings", required + "colour = \"blue\"\nshape = \"round\"\n", "unknown setting colour, shape"},
		{"missing name", "vault = \"/v\"\n", "name and vault are required"},
		{"missing vault", "name = \"acme\"\n", "name and vault are required"},
		{"code roots as one string", required + "code_roots = \"/a:/b\"\n", "code_roots"},
		{"not TOML", required + "kind = \"work\"\nexport PATH=/tmp\n", "line 4"},
		{"repeated setting", required + "name = \"other\"\n", "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configDir := t.TempDir()
			writeManifestIn(t, configDir, tt.content)

			_, err := Load(configDir)

			require.Error(t, err)
			assert.Contains(t, err.Error(), filepath.Join(configDir, manifestName))
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}
