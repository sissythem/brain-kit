// Package worker runs worker sessions: one agent session per task, each in its own detached tmux
// session and primed from a brief in the vault (workers/<slug>.md). What brain-kit keeps about a
// worker between commands is a record in the compartment's config directory, which is machine
// local; what the worker is doing right now is read from tmux each time.
package worker

import (
	"context"
	_ "embed" // for the first prompt
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/frontmatter"
)

//go:embed text/first-prompt.md
var firstPromptFile string

var firstPromptTemplate = template.Must(template.New("first-prompt").Parse(firstPromptFile))

// slugPattern is what a worker's slug may look like. The slug names the brief, the record and the
// tmux session, so it stays to characters that are safe in all three.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Config is what Workers needs to know about its compartment and surroundings.
type Config struct {
	Compartment compartment.Manifest
	// Launcher is the command that starts Claude with the compartment's profile and environment
	// file (`brain run <name>`). Claude's own arguments are added after it.
	Launcher []string
	// Agent is the agent the launcher starts, which decides the arguments it is given.
	Agent Agent
	// Bell is what the bell hook puts in front of a session's name while Claude waits for the
	// user.
	Bell string
	// Now is the clock, for the time a record says its worker started.
	Now func() time.Time
}

// Workers runs the worker sessions of one compartment.
type Workers struct {
	cfg Config
}

// StartOptions are the choices made when a worker starts.
type StartOptions struct {
	Slug string
	// Dir is the folder the worker's session starts in.
	Dir string
	// Worktree asks Claude to work in its own git worktree, named after the slug.
	Worktree bool
}

// New returns Workers for the compartment in cfg.
func New(cfg Config) Workers {
	return Workers{cfg: cfg}
}

// Start launches a worker for the brief workers/<slug>.md, in a new tmux session, and writes its
// record. The brief must exist and the worker must not be running already.
func (w Workers) Start(ctx context.Context, opts StartOptions, out io.Writer) error {
	if err := checkStartOptions(opts); err != nil {
		return err
	}
	if err := w.requireBrief(opts.Slug); err != nil {
		return err
	}
	if _, running := w.liveSession(ctx, opts.Slug); running {
		return fmt.Errorf("worker %s is already running", opts.Slug)
	}
	rec := record{Slug: opts.Slug, Dir: opts.Dir, Worktree: opts.Worktree, SessionID: newSessionID(), Started: w.cfg.Now()}
	if rec.Worktree && w.cfg.Agent == AgentLumo {
		dir, err := addWorktree(ctx, rec.Dir, rec.Slug)
		if err != nil {
			return err
		}
		rec.Dir = dir
	}
	if err := w.writeRecord(rec); err != nil {
		return fmt.Errorf("writing the record of worker %s: %w", rec.Slug, err)
	}
	if err := w.launch(ctx, rec); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "worker %s started in tmux session %s (attach: brain worker attach %s)\n",
		rec.Slug, w.sessionName(rec.Slug), rec.Slug)
	if err != nil || w.cfg.Agent == AgentLumo {
		return err
	}
	_, err = fmt.Fprintln(out, "In a folder Claude has not seen before it first asks whether you trust it: check with brain worker list.")
	return err
}

// List prints one line per recorded worker: its slug, its state in tmux, its brief's status and
// its folder.
func (w Workers) List(ctx context.Context, out io.Writer) error {
	slugs, err := w.slugs()
	if err != nil {
		return fmt.Errorf("listing worker records: %w", err)
	}
	for _, slug := range slugs {
		rec, err := w.readRecord(slug)
		if err != nil {
			return err
		}
		status, err := w.briefStatus(slug)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(out, "%-28s %-11s %-11s %s\n", slug, w.state(ctx, slug), status, rec.Dir); err != nil {
			return err
		}
	}
	return nil
}

// Peek prints the last lines of what a worker's terminal shows, without attaching to it. Blank
// lines are left out.
func (w Workers) Peek(ctx context.Context, slug string, lines int, out io.Writer) error {
	session, err := w.requireLiveSession(ctx, slug)
	if err != nil {
		return err
	}
	screen, err := capturePane(ctx, session)
	if err != nil {
		return err
	}
	shown := lastLines(nonBlankLines(screen), lines)
	if len(shown) == 0 {
		return nil
	}
	_, err = fmt.Fprintln(out, strings.Join(shown, "\n"))
	return err
}

// Attach attaches this terminal to a worker's tmux session, from outside tmux.
func (w Workers) Attach(ctx context.Context, slug string) error {
	session, err := w.requireLiveSession(ctx, slug)
	if err != nil {
		return err
	}
	// tmux takes over the terminal itself, so it gets this process's terminal rather than a
	// writer.
	cmd := exec.CommandContext(ctx, "tmux", "attach-session", "-t", sessionTarget(session))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// SwitchTo moves the current tmux client to a worker's session, from inside tmux, where attaching
// would nest one tmux in another.
func (w Workers) SwitchTo(ctx context.Context, slug string) error {
	session, err := w.requireLiveSession(ctx, slug)
	if err != nil {
		return err
	}
	return runTmux(ctx, "switch-client", "-t", sessionTarget(session))
}

// Send types message into a worker's session and presses Enter, as if the user had typed it.
func (w Workers) Send(ctx context.Context, slug, message string) error {
	session, err := w.requireLiveSession(ctx, slug)
	if err != nil {
		return err
	}
	// -l sends the message as text, so words such as "Enter" in it are not read as keys.
	if err := runTmux(ctx, "send-keys", "-t", paneTarget(session), "-l", "--", message); err != nil {
		return err
	}
	return runTmux(ctx, "send-keys", "-t", paneTarget(session), "Enter")
}

// Stop ends a worker's tmux session, if it still has one, and deletes its record. Its brief stays
// in the vault.
func (w Workers) Stop(ctx context.Context, slug string, out io.Writer) error {
	if _, err := w.requireRecord(slug); err != nil {
		return err
	}
	if session, ok := w.liveSession(ctx, slug); ok {
		if err := runTmux(ctx, "kill-session", "-t", sessionTarget(session)); err != nil {
			return err
		}
	}
	if err := os.Remove(w.recordPath(slug)); err != nil {
		return fmt.Errorf("deleting the record of worker %s: %w", slug, err)
	}
	_, err := fmt.Fprintf(out, "worker %s stopped; its brief stays in the vault\n", slug)
	return err
}

// Revive reopens every recorded worker whose tmux session has ended, after a reboot for instance,
// in the same Claude conversation. Workers whose brief says they are finished or parked stay
// closed. With dryRun, it only prints what it would do. A worker that cannot be reopened is
// reported on errOut and the others are still revived.
func (w Workers) Revive(ctx context.Context, dryRun bool, out, errOut io.Writer) error {
	slugs, err := w.slugs()
	if err != nil {
		return fmt.Errorf("listing worker records: %w", err)
	}
	for _, slug := range slugs {
		if err := w.reviveOne(ctx, slug, dryRun, out, errOut); err != nil {
			return err
		}
	}
	return nil
}

// reviveOne decides what to do with one worker, does it unless dryRun is set, and prints the
// verdict.
func (w Workers) reviveOne(ctx context.Context, slug string, dryRun bool, out, errOut io.Writer) error {
	if _, running := w.liveSession(ctx, slug); running {
		return printVerdict(out, slug, "already running")
	}
	rec, err := w.requireRecord(slug)
	if err != nil {
		return err
	}
	status, err := w.briefStatus(slug)
	if err != nil {
		return err
	}
	if finishedStatuses[status] {
		return printVerdict(out, slug, "left closed (status: "+status+")")
	}
	if dryRun {
		return printVerdict(out, slug, "would revive (status: "+orUnknown(status)+")")
	}
	if err := w.resume(ctx, rec); err != nil {
		_, _ = fmt.Fprintf(errOut, "brain: %v\n", err)
		return printVerdict(errOut, slug, "could not revive (directory "+rec.Dir+")")
	}
	return printVerdict(out, slug, "revived")
}

// finishedStatuses are the brief statuses of a worker that has nothing left to do, or that the
// user has put aside, so revive leaves it closed.
var finishedStatuses = map[string]bool{"done": true, "collected": true, "parked": true}

// resume reopens a worker's own conversation in a new tmux session, in its folder.
func (w Workers) resume(ctx context.Context, rec record) error {
	if info, err := os.Stat(rec.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("worker directory does not exist: %s", rec.Dir)
	}
	return w.openSession(ctx, rec, w.cfg.Agent.resumeArgs(rec)...)
}

// printVerdict prints one line of revive's report: the slug, then what happened to it.
func printVerdict(out io.Writer, slug, verdict string) error {
	_, err := fmt.Fprintf(out, "%-28s %s\n", slug, verdict)
	return err
}

// orUnknown is status, or "unknown" when the brief has none.
func orUnknown(status string) string {
	if status == "" {
		return "unknown"
	}
	return status
}

// checkStartOptions refuses a slug or folder a worker cannot have. The folder goes into the
// worker's record, whose KEY="value" lines have no escaping, so it may not hold a quote, a dollar
// sign, a backtick or a backslash.
func checkStartOptions(opts StartOptions) error {
	if !slugPattern.MatchString(opts.Slug) {
		return errors.New("worker slug must be lower-case letters, digits or dashes")
	}
	if info, err := os.Stat(opts.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("worker directory does not exist: %s", opts.Dir)
	}
	if strings.ContainsAny(opts.Dir, "\"$`\\") {
		return fmt.Errorf("--dir must not contain \", $, ` or \\: '%s'", opts.Dir)
	}
	return nil
}

func (w Workers) briefPath(slug string) string {
	return filepath.Join(w.cfg.Compartment.Vault, "workers", slug+".md")
}

// requireBrief returns an error unless the worker's brief exists and is not empty.
func (w Workers) requireBrief(slug string) error {
	info, err := os.Stat(w.briefPath(slug))
	if err != nil || info.Size() == 0 {
		return fmt.Errorf("no brief at %s; write it first (see the brain-dispatch skill)", w.briefPath(slug))
	}
	return nil
}

// requireRecord returns a worker's record, or an error naming the worker when it has none.
func (w Workers) requireRecord(slug string) (record, error) {
	rec, err := w.readRecord(slug)
	if errors.Is(err, errNoRecord) {
		return record{}, fmt.Errorf("no worker named '%s' in compartment %s", slug, w.cfg.Compartment.Name)
	}
	return rec, err
}

// briefStatus is the `status:` value in a worker's brief, or "" when the brief has none or is
// missing.
func (w Workers) briefStatus(slug string) (string, error) {
	status, err := frontmatter.Value(w.briefPath(slug), "status")
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the status of worker %s: %w", slug, err)
	}
	return status, nil
}

// launch starts a new Claude conversation for a worker, with the session id its record holds and
// the first prompt.
func (w Workers) launch(ctx context.Context, rec record) error {
	prompt, err := w.firstPrompt(rec.Slug)
	if err != nil {
		return err
	}
	return w.openSession(ctx, rec, w.cfg.Agent.startArgs(rec, prompt)...)
}

// firstPrompt is what a worker reads first. Every worker checks its own brief against reality
// before acting on it, and keeps its status current: dispatched, working, blocked or done, then
// collected (or parked by the user).
func (w Workers) firstPrompt(slug string) (string, error) {
	var prompt strings.Builder
	data := map[string]string{"Name": w.cfg.Compartment.Name, "Brief": w.briefPath(slug)}
	if err := firstPromptTemplate.Execute(&prompt, data); err != nil {
		return "", fmt.Errorf("writing the first prompt of worker %s: %w", slug, err)
	}
	// The prompt ends without a newline, so Claude does not receive an empty last line.
	return strings.TrimRight(prompt.String(), "\n"), nil
}

// nonBlankLines splits text into lines, leaving out those that are empty or only spaces.
func nonBlankLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// lastLines returns at most the last n of lines.
func lastLines(lines []string, n int) []string {
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}
