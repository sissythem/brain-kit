package provision

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
)

func TestGuardGivesTheDefaultProfileTheHooksAndSharedSkills(t *testing.T) {
	setup, out := newSetupFor(t)
	configDir := filepath.Join(setup.Home, ".claude")

	err := Guard(configDir, setup)

	require.NoError(t, err)
	assert.Equal(t, []string{`"/home/you/brain-kit/.build/brain" hook session-start`}, commands(t, configDir, "SessionStart"))
	assert.FileExists(t, filepath.Join(configDir, "skills", "brain-persist", "SKILL.md"))
	assert.NoFileExists(t, filepath.Join(configDir, "skills", "brain-standup", "SKILL.md"), "kind-specific skills are not linked")
	assert.Equal(t, "brain hooks and shared skills installed in "+configDir+"\n", out.String())
}

func TestGuardTwiceInstallsEachHookOnce(t *testing.T) {
	setup, _ := newSetupFor(t)
	configDir := filepath.Join(setup.Home, ".claude")
	require.NoError(t, Guard(configDir, setup))

	require.NoError(t, Guard(configDir, setup))

	assert.Len(t, commands(t, configDir, "SessionStart"), 1)
}

func TestGuardRefusesACompartmentsProfile(t *testing.T) {
	setup, _ := newSetupFor(t)
	require.NoError(t, New(context.Background(), NewOptions{Name: "acme", Kind: compartment.KindWork}, setup))
	configDir := filepath.Join(setup.Home, ".claude-acme")
	before, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	require.NoError(t, err)

	err = Guard(configDir, setup)

	assert.EqualError(t, err, configDir+" is a compartment; its own hooks already apply")
	after, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	require.NoError(t, err)
	assert.Equal(t, before, after)
}
