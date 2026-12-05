package hook

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubTmux puts a tmux on PATH whose session is named in a file, starting as session. It returns
// the file, and the file that records each rename.
func stubTmux(t *testing.T, session string) (state, renames string) {
	t.Helper()
	dir := t.TempDir()
	state, renames = filepath.Join(dir, "session"), filepath.Join(dir, "renames")
	script := `#!/bin/sh
case "$1" in
  display-message) cat "` + state + `" ;;
  rename-session) printf '%s\n' "$3" >"` + state + `"; printf '%s\n' "$3" >>"` + renames + `" ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o700))
	require.NoError(t, os.WriteFile(state, []byte(session+"\n"), 0o600))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return state, renames
}

func readLine(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.TrimRight(string(content), "\n")
}

func TestMarkWaitingPutsTheBellInFront(t *testing.T) {
	state, _ := stubTmux(t, "a-billing")

	err := MarkWaiting(context.Background(), true)

	require.NoError(t, err)
	assert.Equal(t, Bell+"a-billing", readLine(t, state))
}

func TestMarkWaitingOnABelledSessionRenamesNothing(t *testing.T) {
	_, renames := stubTmux(t, Bell+"a-billing")

	err := MarkWaiting(context.Background(), true)

	require.NoError(t, err)
	assert.NoFileExists(t, renames)
}

func TestClearWaitingTakesTheBellOff(t *testing.T) {
	state, _ := stubTmux(t, Bell+"a-billing")

	err := ClearWaiting(context.Background(), true)

	require.NoError(t, err)
	assert.Equal(t, "a-billing", readLine(t, state))
}

func TestClearWaitingWithoutABellRenamesNothing(t *testing.T) {
	_, renames := stubTmux(t, "a-billing")

	err := ClearWaiting(context.Background(), true)

	require.NoError(t, err)
	assert.NoFileExists(t, renames)
}

func TestBellOutsideTmuxDoesNothing(t *testing.T) {
	_, renames := stubTmux(t, "a-billing")

	require.NoError(t, MarkWaiting(context.Background(), false))
	require.NoError(t, ClearWaiting(context.Background(), false))

	assert.NoFileExists(t, renames)
}

func TestMarkWaitingReportsATmuxFailure(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := MarkWaiting(context.Background(), true)

	assert.ErrorContains(t, err, "reading the tmux session name")
}
