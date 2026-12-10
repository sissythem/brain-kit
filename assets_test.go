package brainkit

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAssetsHoldTheSkillsAndTheVaultTemplate(t *testing.T) {
	for _, path := range []string{
		"skills/brain-persist/SKILL.md",
		"templates/CLAUDE.brain.md",
		"templates/vault/00-home/top-of-mind.md",
		"templates/vault/inbox/.gitkeep",
		"templates/vault/outbox/.gitkeep",
	} {
		_, err := fs.Stat(Assets, path)

		assert.NoError(t, err, path)
	}
}
