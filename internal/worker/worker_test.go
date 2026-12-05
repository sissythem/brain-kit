package worker

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// bell stands in for the bell hook's prefix, which cmd/brain passes in.
const bell = "🔔 "

// started is the fixed clock of every test.
var started = time.Date(2026, 12, 5, 9, 30, 0, 0, time.Local)

// fixture is one compartment with a tmux server of its own, and a launcher that stands in for
// `brain run` by recording its arguments and staying alive like a Claude session.
type fixture struct {
	workers   Workers
	configDir string
	vault     string
	codeDir   string
	// calls is where the launcher records its arguments, one per line.
	calls string
}

// newFixture starts with a private tmux server, killed when the test ends, so tests never see or
// touch the user's sessions. The socket folder is kept short because a socket path is limited to
// about a hundred bytes on macOS.
func newFixture(t *testing.T, launcherScript string) fixture {
	t.Helper()
	socketDir, err := os.MkdirTemp("", "bkw")
	require.NoError(t, err)
	t.Setenv("TMUX_TMPDIR", socketDir)
	t.Setenv("TMUX", "")
	require.NoError(t, os.Unsetenv("TMUX"))
	t.Cleanup(func() {
		_ = exec.Command("tmux", "kill-server").Run()
		_ = os.RemoveAll(socketDir)
	})

	root := t.TempDir()
	f := fixture{
		configDir: filepath.Join(root, "config"),
		vault:     filepath.Join(root, "vault"),
		codeDir:   filepath.Join(root, "code"),
		calls:     filepath.Join(root, "calls"),
	}
	for _, dir := range []string{f.configDir, filepath.Join(f.vault, "workers"), f.codeDir} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}
	launcher := filepath.Join(root, "launcher")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >\"" + f.calls + "\"\n" + launcherScript + "\nsleep 30\n"
	require.NoError(t, os.WriteFile(launcher, []byte(script), 0o700))
	f.workers = New(Config{
		Compartment: compartment.Manifest{Name: "acme", Vault: f.vault, TmuxPrefix: "a-", ConfigDir: f.configDir},
		Launcher:    []string{launcher, "run", "acme"},
		Bell:        bell,
		Now:         func() time.Time { return started },
	})
	return f
}

func (f fixture) writeBrief(t *testing.T, slug, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(f.vault, "workers", slug+".md"), []byte(content), 0o600))
}

// start starts a worker with a brief and waits until its launcher has run.
func (f fixture) start(t *testing.T, slug string) {
	t.Helper()
	f.writeBrief(t, slug, "# "+slug+"\n")
	require.NoError(t, f.workers.Start(context.Background(), StartOptions{Slug: slug, Dir: f.codeDir}, &bytes.Buffer{}))
	require.Eventually(t, func() bool { return fileExists(f.calls) }, 5*time.Second, 20*time.Millisecond)
}

func (f fixture) list(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, f.workers.List(context.Background(), &out))
	return out.String()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasSession(name string) bool {
	return exec.Command("tmux", "has-session", "-t", "="+name).Run() == nil
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func TestStartLaunchesClaudeInATmuxSessionWithTheFirstPrompt(t *testing.T) {
	f := newFixture(t, "")
	f.writeBrief(t, "parser", "# parser\n")
	var out bytes.Buffer

	err := f.workers.Start(context.Background(), StartOptions{Slug: "parser", Dir: f.codeDir}, &out)

	require.NoError(t, err)
	assert.True(t, hasSession("a-parser"))
	assert.Equal(t, "worker parser started in tmux session a-parser (attach: brain worker attach parser)\n"+
		"In a folder Claude has not seen before it first asks whether you trust it: check with brain worker list.\n", out.String())
	require.Eventually(t, func() bool { return fileExists(f.calls) }, 5*time.Second, 20*time.Millisecond)
	rec, err := f.workers.readRecord("parser")
	require.NoError(t, err)
	prompt, err := f.workers.firstPrompt("parser")
	require.NoError(t, err)
	assert.Equal(t, "run\nacme\n--session-id\n"+rec.SessionID+"\n--name\nparser\n"+prompt+"\n", readFile(t, f.calls))
}

func TestStartWritesTheRecordFile(t *testing.T) {
	f := newFixture(t, "")

	f.start(t, "parser")

	content, err := os.ReadFile(filepath.Join(f.configDir, "workers", "parser.env"))
	require.NoError(t, err)
	rec, err := f.workers.readRecord("parser")
	require.NoError(t, err)
	assert.Equal(t, "WORKER_SLUG=\"parser\"\nWORKER_DIR=\""+f.codeDir+"\"\nWORKER_WORKTREE=\"no\"\n"+
		"WORKER_SESSION_ID=\""+rec.SessionID+"\"\nWORKER_STARTED=\"2026-12-05T09:30:00\"\n", string(content))
}

func TestStartWithWorktreeAsksClaudeForAWorktree(t *testing.T) {
	f := newFixture(t, "")
	f.writeBrief(t, "parser", "# parser\n")

	err := f.workers.Start(context.Background(), StartOptions{Slug: "parser", Dir: f.codeDir, Worktree: true}, &bytes.Buffer{})

	require.NoError(t, err)
	require.Eventually(t, func() bool { return fileExists(f.calls) }, 5*time.Second, 20*time.Millisecond)
	assert.Contains(t, readFile(t, f.calls), "--name\nparser\n--worktree\nparser\n")
	assert.Contains(t, readFile(t, filepath.Join(f.configDir, "workers", "parser.env")), `WORKER_WORKTREE="yes"`)
}

func TestStartRefusesWhatAWorkerCannotHave(t *testing.T) {
	f := newFixture(t, "")
	f.writeBrief(t, "parser", "# parser\n")
	f.writeBrief(t, "empty", "")
	quoted := filepath.Join(t.TempDir(), `say "hi"`)
	require.NoError(t, os.Mkdir(quoted, 0o700))
	tests := []struct {
		name string
		opts StartOptions
		want string
	}{
		{"upper-case slug", StartOptions{Slug: "Parser", Dir: f.codeDir}, "worker slug must be lower-case letters, digits or dashes"},
		{"slug starting with a dash", StartOptions{Slug: "-parser", Dir: f.codeDir}, "worker slug must be lower-case letters, digits or dashes"},
		{"missing folder", StartOptions{Slug: "parser", Dir: "/nonexistent"}, "worker directory does not exist: /nonexistent"},
		{"folder with a quote", StartOptions{Slug: "parser", Dir: quoted}, "--dir must not contain \", $, ` or \\: '" + quoted + "'"},
		{"no brief", StartOptions{Slug: "nobrief", Dir: f.codeDir}, "no brief at " + f.vault + "/workers/nobrief.md; write it first (see the brain-dispatch skill)"},
		{"empty brief", StartOptions{Slug: "empty", Dir: f.codeDir}, "no brief at " + f.vault + "/workers/empty.md; write it first (see the brain-dispatch skill)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := f.workers.Start(context.Background(), tt.opts, &bytes.Buffer{})

			assert.EqualError(t, err, tt.want)
			assert.NoFileExists(t, filepath.Join(f.configDir, "workers", tt.opts.Slug+".env"))
		})
	}
}

func TestStartWhenTheWorkerIsRunningFails(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	require.NoError(t, exec.Command("tmux", "rename-session", "-t", "=a-parser", bell+"a-parser").Run())

	err := f.workers.Start(context.Background(), StartOptions{Slug: "parser", Dir: f.codeDir}, &bytes.Buffer{})

	assert.EqualError(t, err, "worker parser is already running")
}

func TestListShowsStateBriefStatusAndFolder(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	f.writeBrief(t, "parser", "---\nstatus: working\n---\n# parser\n")

	out := f.list(t)

	assert.Equal(t, "parser                       working     working     "+f.codeDir+"\n", out)
}

func TestListShowsAWorkerWithTheBellAsWaiting(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	require.NoError(t, exec.Command("tmux", "rename-session", "-t", "=a-parser", bell+"a-parser").Run())

	out := f.list(t)

	assert.Regexp(t, `^parser +waiting `, out)
}

func TestListShowsAWorkerWhoseSessionEndedAsGone(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-parser").Run())

	out := f.list(t)

	assert.Regexp(t, `^parser +gone `, out)
}

func TestListShowsAWorkerAtTheTrustQuestionAsNeedsTrust(t *testing.T) {
	f := newFixture(t, `printf ' Yes, I trust this folder\n'`)
	f.start(t, "parser")

	require.Eventually(t, func() bool {
		return regexp.MustCompile(`^parser +needs-trust `).MatchString(f.list(t))
	}, 5*time.Second, 50*time.Millisecond)
}

func TestListReadsARecordFile(t *testing.T) {
	f := newFixture(t, "")
	record := "WORKER_SLUG=\"old\"\nWORKER_DIR=\"/home/you/code/acme\"\nWORKER_WORKTREE=\"yes\"\n" +
		"WORKER_SESSION_ID=\"0b5c7e0e-3f0a-4d43-9a43-7f1e2c9d8a11\"\nWORKER_STARTED=\"2026-12-01T08:00:00\"\n"
	require.NoError(t, os.MkdirAll(filepath.Join(f.configDir, "workers"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(f.configDir, "workers", "old.env"), []byte(record), 0o600))

	out := f.list(t)

	assert.Equal(t, "old                          gone                    /home/you/code/acme\n", out)
}

func TestListWithADamagedRecordNamesIt(t *testing.T) {
	f := newFixture(t, "")
	path := filepath.Join(f.configDir, "workers", "old.env")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("WORKER_DIR=\"/d\"\nWORKER_SESSION_ID=\"x\"\nWORKER_MOOD=\"fine\"\n"), 0o600))

	err := f.workers.List(context.Background(), &bytes.Buffer{})

	assert.EqualError(t, err, path+": unknown setting WORKER_MOOD")
}

func TestPeekShowsTheLastLinesWithoutBlankOnes(t *testing.T) {
	f := newFixture(t, `printf 'one\n\n   \ntwo\nthree\n'`)
	f.start(t, "parser")
	var out bytes.Buffer

	require.Eventually(t, func() bool {
		out.Reset()
		return f.workers.Peek(context.Background(), "parser", 2, &out) == nil && out.String() == "two\nthree\n"
	}, 5*time.Second, 50*time.Millisecond)
}

func TestPeekWithoutASessionSaysHowToBringItBack(t *testing.T) {
	f := newFixture(t, "")

	err := f.workers.Peek(context.Background(), "parser", 30, &bytes.Buffer{})

	assert.EqualError(t, err, "worker parser has no running tmux session (try: brain worker revive)")
}

func TestSendTypesTheMessageAndPressesEnter(t *testing.T) {
	f := newFixture(t, `read -r line; printf '%s' "$line" >"$(dirname "$0")/received"`)
	received := filepath.Join(filepath.Dir(f.calls), "received")
	f.start(t, "parser")

	err := f.workers.Send(context.Background(), "parser", "Enter the plan; then say done")

	require.NoError(t, err)
	require.Eventually(t, func() bool { return fileExists(received) }, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, "Enter the plan; then say done", readFile(t, received))
}

func TestStopEndsTheSessionAndDeletesTheRecord(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	var out bytes.Buffer

	err := f.workers.Stop(context.Background(), "parser", &out)

	require.NoError(t, err)
	assert.False(t, hasSession("a-parser"))
	assert.NoFileExists(t, filepath.Join(f.configDir, "workers", "parser.env"))
	assert.FileExists(t, filepath.Join(f.vault, "workers", "parser.md"))
	assert.Equal(t, "worker parser stopped; its brief stays in the vault\n", out.String())
}

func TestStopAWorkerWhoseSessionEndedDeletesTheRecord(t *testing.T) {
	f := newFixture(t, "")
	f.start(t, "parser")
	require.NoError(t, exec.Command("tmux", "kill-session", "-t", "=a-parser").Run())

	err := f.workers.Stop(context.Background(), "parser", &bytes.Buffer{})

	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(f.configDir, "workers", "parser.env"))
}

func TestStopAnUnknownWorkerFails(t *testing.T) {
	f := newFixture(t, "")

	err := f.workers.Stop(context.Background(), "nobody", &bytes.Buffer{})

	assert.EqualError(t, err, "no worker named 'nobody' in compartment acme")
}

// The first prompt is text a Claude session acts on, so a change to its wording should be a
// decision, not an accident: the test holds it word for word.
func TestFirstPromptWording(t *testing.T) {
	workers := New(Config{Compartment: compartment.Manifest{Name: "acme", Vault: "/home/you/brains/acme/vault"}})

	prompt, err := workers.firstPrompt("parser")

	require.NoError(t, err)
	assert.Equal(t, strings.Join([]string{
		"You are a worker session for the 'acme' compartment. Your brief is /home/you/brains/acme/vault/workers/parser.md.",
		"Read it now. Before doing anything else, check its premises against reality (the files, branches,",
		"tickets and facts it names) and tell me any that are wrong or missing. Then propose a short plan",
		"and wait for my approval.",
		"Keep the brief current as you work: set `status: working` in its frontmatter when you start;",
		"`status: blocked` with a `blocker:` line when you need someone (code work that has raised a pull",
		"or merge request ends here, with `blocker: awaiting review of <link>`, since only a person",
		"merges); `status: done` when the work is finished and nothing is left to merge. Update its",
		"Status section at each step. Do not edit 00-home/top-of-mind.md: the main session owns it.",
	}, "\n"), prompt)
}

func TestNewSessionIDIsARandomUUID(t *testing.T) {
	first, second := newSessionID(), newSessionID()

	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, first)
	assert.NotEqual(t, first, second)
}
