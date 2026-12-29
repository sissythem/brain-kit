package hook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gitVault makes the test compartment's vault a repository with one commit.
func gitVault(t *testing.T, home string) string {
	t.Helper()
	vault := filepath.Join(home, "brains", "acme", "vault")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "t")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "t@example.org")
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "create vault"}} {
		require.NoError(t, exec.Command("git", append([]string{"-C", vault}, args...)...).Run())
	}
	return vault
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, "%s", out)
	return string(out)
}

func toolCall(t *testing.T, env Env, json string) {
	t.Helper()
	require.NoError(t, ClaimVaultWrites(context.Background(), env, strings.NewReader(json)))
}

func TestSessionEndCommitsWhatTheSessionWroteAndNotAnotherSessionsWork(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := gitVault(t, home)
	env := startEnv(home, codeRoot)
	cwd := `"cwd":"` + codeRoot + `"`

	// This session writes one note with the Write tool and another with a shell command.
	written := filepath.Join(vault, "sessions", "mine.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(written), 0o700))
	require.NoError(t, os.WriteFile(written, []byte("mine\n"), 0o600))
	toolCall(t, env, `{"session_id":"me",`+cwd+`,"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"`+written+`"}}`)
	toolCall(t, env, `{"session_id":"me",`+cwd+`,"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"echo"}}`)
	require.NoError(t, os.WriteFile(filepath.Join(vault, "00-home", "backlog.md"), []byte("# Backlog\n"), 0o600))
	toolCall(t, env, `{"session_id":"me",`+cwd+`,"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"echo"}}`)
	// Another session, still running, writes its own note.
	theirs := filepath.Join(vault, "sessions", "theirs.md")
	require.NoError(t, os.WriteFile(theirs, []byte("theirs\n"), 0o600))
	toolCall(t, env, `{"session_id":"them",`+cwd+`,"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{"file_path":"`+theirs+`"}}`)
	var notices bytes.Buffer

	err := SessionEnd(context.Background(), env, strings.NewReader(`{"session_id":"me",`+cwd+`}`), &notices)

	require.NoError(t, err)
	assert.Empty(t, notices.String())
	assert.Equal(t, "00-home/backlog.md\nsessions/mine.md\n", gitOut(t, vault, "show", "--format=", "--name-only", "HEAD"))
	assert.Equal(t, "?? sessions/theirs.md\n", gitOut(t, vault, "status", "--porcelain", "--untracked-files=all"))
	assert.NoFileExists(t, filepath.Join(vault, ".git", "brain", "claims", "me"), "the ended session's claims are released")
	assert.FileExists(t, filepath.Join(vault, ".git", "brain", "claims", "them"))
}

func TestClaimVaultWritesReadsLumoCodesInput(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := gitVault(t, home)
	env := startEnv(home, codeRoot)
	env.WorkingDir = codeRoot
	written := filepath.Join(vault, "mine.md")
	relative, err := filepath.Rel(codeRoot, written)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(written, []byte("mine\n"), 0o600))

	toolCall(t, env, `{"session_id":"me","event":"post_tool","tool":"filesystem__fs_write","args":{"path":"`+relative+`"}}`)
	toolCall(t, env, `{"session_id":"me","event":"pre_tool","tool":"bash__run","args":{"command":"echo"}}`)
	require.NoError(t, os.WriteFile(filepath.Join(vault, "shell.md"), []byte("shell\n"), 0o600))
	toolCall(t, env, `{"session_id":"me","event":"post_tool","tool":"bash__run","args":{"command":"echo"},"output":""}`)

	claims, err := os.ReadFile(filepath.Join(vault, ".git", "brain", "claims", "me"))
	require.NoError(t, err)
	assert.Equal(t, "mine.md\x00shell.md\x00", string(claims))
}

func TestClaimVaultWritesOutsideCompartmentsDoesNothing(t *testing.T) {
	home, _ := newHome(t)

	err := ClaimVaultWrites(context.Background(), startEnv(home, home), strings.NewReader(
		`{"session_id":"me","cwd":"`+home+`","hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/tmp/x.md"}}`))

	assert.NoError(t, err)
}

func TestClaimVaultWritesClaimsANotebookAndNeedsASessionID(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := gitVault(t, home)
	env := startEnv(home, codeRoot)
	notebook := filepath.Join(vault, "analysis.ipynb")
	require.NoError(t, os.WriteFile(notebook, []byte("{}\n"), 0o600))

	toolCall(t, env, `{"session_id":"","cwd":"`+codeRoot+`","hook_event_name":"PostToolUse","tool_name":"NotebookEdit","tool_input":{"notebook_path":"`+notebook+`"}}`)
	_, err := os.Stat(filepath.Join(vault, ".git", "brain", "claims"))
	assert.True(t, os.IsNotExist(err), "no session id, no claim")

	// No cwd in the input: the hook's own folder stands in for it.
	toolCall(t, env, `{"session_id":"me","hook_event_name":"PostToolUse","tool_name":"NotebookEdit","tool_input":{"notebook_path":"`+notebook+`"}}`)
	claims, err := os.ReadFile(filepath.Join(vault, ".git", "brain", "claims", "me"))
	require.NoError(t, err)
	assert.Equal(t, "analysis.ipynb\x00", string(claims))
}
