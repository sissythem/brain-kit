package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const binary = "/home/you/brain-kit/.build/brain"

// readSettings parses settings.json loosely, for assertions.
func readSettings(t *testing.T, configDir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	require.NoError(t, err)
	var settings map[string]any
	require.NoError(t, json.Unmarshal(data, &settings))
	return settings
}

func commands(t *testing.T, configDir, event string) []string {
	t.Helper()
	hooks := readSettings(t, configDir)["hooks"].(map[string]any)
	var found []string
	for _, entry := range hooks[event].([]any) {
		for _, h := range entry.(map[string]any)["hooks"].([]any) {
			found = append(found, h.(map[string]any)["command"].(string))
		}
	}
	return found
}

func TestInstallHooksInAProfileWithoutSettings(t *testing.T) {
	configDir := t.TempDir()

	err := InstallHooks(configDir, binary)

	require.NoError(t, err)
	assert.Equal(t, []string{`"` + binary + `" hook session-start`}, commands(t, configDir, "SessionStart"))
	assert.Equal(t, []string{`"` + binary + `" hook session-end`}, commands(t, configDir, "SessionEnd"))
	assert.Equal(t, []string{`"` + binary + `" hook bell-mark`}, commands(t, configDir, "Notification"))
	assert.Equal(t, []string{`"` + binary + `" hook bell-mark`}, commands(t, configDir, "Stop"))
	assert.Equal(t, []string{`"` + binary + `" hook bell-clear`}, commands(t, configDir, "UserPromptSubmit"))
	start := readSettings(t, configDir)["hooks"].(map[string]any)["SessionStart"].([]any)[0].(map[string]any)
	assert.Equal(t, "startup|resume|clear|compact", start["matcher"])
	assert.Equal(t, []string{`"` + binary + `" hook vault-claim`}, commands(t, configDir, "PreToolUse"))
	assert.Equal(t, []string{`"` + binary + `" hook vault-claim`}, commands(t, configDir, "PostToolUse"))
	hooks := readSettings(t, configDir)["hooks"].(map[string]any)
	assert.Equal(t, "Bash", hooks["PreToolUse"].([]any)[0].(map[string]any)["matcher"])
	assert.Equal(t, "Write|Edit|MultiEdit|NotebookEdit|Bash", hooks["PostToolUse"].([]any)[0].(map[string]any)["matcher"])
}

func TestInstallHooksReplacesAnEarlierBinaryPathAndKeepsOthers(t *testing.T) {
	configDir := t.TempDir()
	existing := `{
  "model": "opus",
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "echo foreign"}]},
      {"hooks": [{"type": "command", "command": "\"/opt/old/brain\" hook bell-mark", "timeout": 5}]}
    ],
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "guard.sh"}]}]
  },
  "permissions": {"allow": ["Bash(git status)"]}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(existing), 0o600))

	err := InstallHooks(configDir, binary)

	require.NoError(t, err)
	assert.Equal(t, []string{"echo foreign", `"` + binary + `" hook bell-mark`}, commands(t, configDir, "Stop"))
	assert.Equal(t, []string{"guard.sh", `"` + binary + `" hook vault-claim`}, commands(t, configDir, "PreToolUse"))
	settings := readSettings(t, configDir)
	assert.Equal(t, "opus", settings["model"])
	assert.NotNil(t, settings["permissions"])
}

func TestInstallHooksTwiceAddsEachHookOnce(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, InstallHooks(configDir, binary))

	err := InstallHooks(configDir, "/usr/local/bin/brain")

	require.NoError(t, err)
	assert.Equal(t, []string{`"/usr/local/bin/brain" hook session-start`}, commands(t, configDir, "SessionStart"))
}

func TestInstallHooksKeepsTheOrderOfTheSettings(t *testing.T) {
	configDir := t.TempDir()
	existing := `{"zeta": 1, "hooks": {}, "alpha": 2}`
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(existing), 0o600))

	require.NoError(t, InstallHooks(configDir, binary))

	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	require.NoError(t, err)
	text := string(data)
	assert.Less(t, strings.Index(text, `"zeta"`), strings.Index(text, `"hooks"`))
	assert.Less(t, strings.Index(text, `"hooks"`), strings.Index(text, `"alpha"`))
}

func TestInstallHooksRefusesSettingsItCannotRead(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(`{"hooks": []}`), 0o600))

	err := InstallHooks(configDir, binary)

	assert.ErrorContains(t, err, "hooks is not an object")
}
