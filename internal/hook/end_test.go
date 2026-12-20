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

func TestSessionEndCommitsTheVault(t *testing.T) {
	home, codeRoot := newHome(t)
	vault := filepath.Join(home, "brains", "acme", "vault")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.org")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.org")
	require.NoError(t, exec.Command("git", "-C", vault, "init", "-q").Run())
	var notices bytes.Buffer

	err := SessionEnd(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &notices)

	require.NoError(t, err)
	assert.Empty(t, notices.String())
	status, err := exec.Command("git", "-C", vault, "status", "--porcelain").Output()
	require.NoError(t, err)
	assert.Empty(t, string(status))
}

func TestSessionEndOutsideCompartmentsDoesNothing(t *testing.T) {
	home, _ := newHome(t)
	var notices bytes.Buffer

	err := SessionEnd(context.Background(), startEnv(home, home), strings.NewReader(`{"cwd":"`+home+`"}`), &notices)

	require.NoError(t, err)
	assert.Empty(t, notices.String())
}

func TestSessionEndReportsAFailureAndCarriesOn(t *testing.T) {
	home, codeRoot := newHome(t)
	var notices bytes.Buffer

	// The vault is not a git repository, so the snapshot fails; the hook still succeeds.
	err := SessionEnd(context.Background(), startEnv(home, codeRoot), strings.NewReader(`{"cwd":"`+codeRoot+`"}`), &notices)

	require.NoError(t, err)
	assert.Contains(t, notices.String(), "brain: git status")
}
