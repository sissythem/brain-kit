package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const brainTemplate = "## Brain\n\nThis Claude profile is one compartment.\n"

func readInstructions(t *testing.T, configDir string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(configDir, "CLAUDE.md"))
	require.NoError(t, err)
	return string(content)
}

func TestSeedInstructionsInAProfileWithoutCLAUDEmd(t *testing.T) {
	configDir := t.TempDir()

	require.NoError(t, SeedInstructions(configDir, []byte(brainTemplate)))

	assert.Equal(t, brainTemplate, readInstructions(t, configDir))
}

func TestSeedInstructionsKeepsTheUsersOwnInstructions(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "CLAUDE.md"), []byte("# Mine\n\n- Use British English.\n"), 0o600))

	require.NoError(t, SeedInstructions(configDir, []byte(brainTemplate)))

	assert.Equal(t, "# Mine\n\n- Use British English.\n\n"+brainTemplate, readInstructions(t, configDir))
}

func TestSeedInstructionsTwiceAddsTheSectionOnce(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, SeedInstructions(configDir, []byte(brainTemplate)))

	require.NoError(t, SeedInstructions(configDir, []byte(brainTemplate)))

	assert.Equal(t, 1, strings.Count(readInstructions(t, configDir), "## Brain"))
}

func TestSeedInstructionsKeepsAnEditedBrainSection(t *testing.T) {
	configDir := t.TempDir()
	edited := "## Brain\n\n- My own rule about this profile.\n"
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "CLAUDE.md"), []byte(edited), 0o600))

	require.NoError(t, SeedInstructions(configDir, []byte(brainTemplate)))

	assert.Equal(t, edited, readInstructions(t, configDir))
}
