package worker

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// endSession ends a worker's tmux session, as a reboot would, and forgets its launcher's last
// call.
func (f fixture) endSession(t *testing.T, slug string) {
	t.Helper()
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-"+slug).Run())
	require.NoError(t, os.Remove(f.calls))
}

func TestReviveResumesTheSameConversation(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	f.endSession(t, "parser")
	rec, err := f.workers.readRecord("parser")
	require.NoError(t, err)
	var out bytes.Buffer

	err = f.workers.Revive(context.Background(), false, &out, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "parser                       revived\n", out.String())
	assert.True(t, hasSession("a-parser"))
	require.Eventually(t, func() bool { return fileExists(f.calls) }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, "run\nacme\n--resume\n"+rec.SessionID+"\n", readFile(t, f.calls))
}

func TestReviveLeavesFinishedAndRunningWorkersAlone(t *testing.T) {
	f := newFixture(t, "")
	for _, slug := range []string{"done", "collected", "parked", "running"} {
		f.start(t, slug)
		require.NoError(t, os.Remove(f.calls))
	}
	for _, slug := range []string{"done", "collected", "parked"} {
		f.writeBrief(t, slug, "---\nstatus: "+slug+"\n---\n")
		require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-"+slug).Run())
	}
	require.NoError(t, exec.Command("tmux", "rename-session", "-t", "=a-running", bell+"a-running").Run())
	var out bytes.Buffer

	err := f.workers.Revive(context.Background(), false, &out, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "collected                    left closed (status: collected)\n"+
		"done                         left closed (status: done)\n"+
		"parked                       left closed (status: parked)\n"+
		"running                      already running\n", out.String())
	assert.False(t, hasSession("a-done"))
	assert.NoFileExists(t, f.calls)
}

func TestReviveDryRunStartsNothing(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	f.start(t, "lexer")
	f.writeBrief(t, "lexer", "---\nstatus: blocked\n---\n")
	f.endSession(t, "parser")
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-lexer").Run())
	var out bytes.Buffer

	err := f.workers.Revive(context.Background(), true, &out, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "lexer                        would revive (status: blocked)\n"+
		"parser                       would revive (status: unknown)\n", out.String())
	assert.False(t, hasSession("a-parser"))
	assert.False(t, hasSession("a-lexer"))
}

func TestReviveReportsAWorkerWhoseFolderIsGoneAndRevivesTheRest(t *testing.T) {
	f := newFixture(t, "")
	gone := filepath.Join(t.TempDir(), "gone")
	require.NoError(t, os.Mkdir(gone, 0o700))
	f.writeBrief(t, "away", "# away\n")
	require.NoError(t, f.workers.Start(context.Background(), StartOptions{Slug: "away", Dir: gone}, &bytes.Buffer{}))
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-away").Run())
	require.NoError(t, os.Remove(gone))
	f.start(t, "parser")
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-parser").Run())
	var out, errOut bytes.Buffer

	err := f.workers.Revive(context.Background(), false, &out, &errOut)

	require.NoError(t, err)
	assert.Equal(t, "parser                       revived\n", out.String())
	assert.Equal(t, "brain: worker directory does not exist: "+gone+"\n"+
		"away                         could not revive (directory "+gone+")\n", errOut.String())
	assert.True(t, hasSession("a-parser"))
}
