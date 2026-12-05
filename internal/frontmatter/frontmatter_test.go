package frontmatter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValue(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"value in frontmatter", "---\ndate: 2026-12-04\nproject: billing\n---\n", "billing"},
		{"no frontmatter", "# Note\nproject: billing\n", ""},
		{"key after the frontmatter", "---\ndate: 2026-12-04\n---\nproject: billing\n", ""},
		{"key missing", "---\ndate: 2026-12-04\n---\n", ""},
		{"spaces after the colon", "---\nproject:   billing\n---\n", "billing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "note.md")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

			got, err := Value(path, "project")

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValueOfAMissingFileFails(t *testing.T) {
	_, err := Value(filepath.Join(t.TempDir(), "missing.md"), "project")

	assert.Error(t, err)
}
