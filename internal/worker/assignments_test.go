package worker

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeAssignments(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parser.env")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestReadAssignmentsSkipsBlankLinesAndComments(t *testing.T) {
	path := writeAssignments(t, "# A worker record.\nWORKER_SLUG=\"parser\"\n\n  WORKER_DIR=\"/home/you/code/acme\"  \n")

	values, err := readAssignments(path)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"WORKER_SLUG": "parser", "WORKER_DIR": "/home/you/code/acme"}, values)
}

func TestReadAssignmentsKeepsTheLastValueOfARepeatedKey(t *testing.T) {
	path := writeAssignments(t, "WORKER_SLUG=\"parser\"\nWORKER_SLUG=\"lexer\"\n")

	values, err := readAssignments(path)

	require.NoError(t, err)
	assert.Equal(t, "lexer", values["WORKER_SLUG"])
}

func TestReadAssignmentsRefusesLinesItCannotTrust(t *testing.T) {
	const first = "WORKER_SLUG=\"parser\"\n"
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"unquoted value", "WORKER_SLUG=parser\n", "line 1: not a KEY=\"value\" setting"},
		{"command substitution", first + "WORKER_DIR=\"$(rm -rf ~)\"\n", "line 2: not a KEY=\"value\" setting"},
		{"backticks", first + "WORKER_DIR=\"`id`\"\n", "line 2: not a KEY=\"value\" setting"},
		{"backslash", first + "WORKER_DIR=\"C:\\code\"\n", "line 2: not a KEY=\"value\" setting"},
		{"shell command", first + "export PATH=/tmp\n", "line 2: not a KEY=\"value\" setting"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeAssignments(t, tt.content)

			_, err := readAssignments(path)

			require.Error(t, err)
			assert.Contains(t, err.Error(), path)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestReadAssignmentsWithoutTheFileReturnsErrNotExist(t *testing.T) {
	_, err := readAssignments(filepath.Join(t.TempDir(), "missing.env"))

	assert.ErrorIs(t, err, fs.ErrNotExist)
}
