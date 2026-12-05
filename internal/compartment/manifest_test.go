package compartment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fullManifest is a brain.toml with every setting, comments included.
const fullManifest = `# Compartment manifest. ` + "`brain retire acme`" + ` deletes what is listed here.
name = "acme"
vault = "/home/you/brains/acme/vault"
# work | project | personal: decides the skills it gets and where its content may go.
kind = "work"
code_roots = ["/home/you/code/acme", "/mnt/data/code/acme"]
tmux_prefix = "a-"
# How session ends reach the remote: push (commit to the branch) or pr (one pull request per session).
sync = "pr"
default_profile = "load"
# Things to revoke by hand at retirement (tokens, SSH keys, cloud profiles).
credentials = ["acme GitHub token", "~/.ssh/id_acme"]
`

// writeManifest writes content as the brain.toml of a new config directory and returns the
// directory.
func writeManifest(t *testing.T, content string) string {
	t.Helper()
	configDir := t.TempDir()
	writeManifestIn(t, configDir, content)
	return configDir
}

func writeManifestIn(t *testing.T, configDir, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(configDir, manifestName), []byte(content), 0o600))
}

func TestLoadReadsEverySetting(t *testing.T) {
	configDir := writeManifest(t, fullManifest)

	manifest, err := Load(configDir)

	require.NoError(t, err)
	assert.Equal(t, Manifest{
		Name:           "acme",
		Vault:          "/home/you/brains/acme/vault",
		Kind:           KindWork,
		CodeRoots:      []string{"/home/you/code/acme", "/mnt/data/code/acme"},
		TmuxPrefix:     "a-",
		Sync:           SyncPR,
		DefaultProfile: ProfileLoad,
		Credentials:    []string{"acme GitHub token", "~/.ssh/id_acme"},
		ConfigDir:      configDir,
	}, manifest)
}

func TestLoadWithoutManifestReturnsErrNoManifest(t *testing.T) {
	_, err := Load(t.TempDir())

	assert.ErrorIs(t, err, ErrNoManifest)
}
