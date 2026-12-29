package hook

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/flow"
	"github.com/sissythem/brain-kit/internal/search"
	"github.com/sissythem/brain-kit/internal/vault"
)

//go:embed text/*.md
var textFiles embed.FS

var texts = template.Must(template.ParseFS(textFiles, "text/*.md"))

// The parts of the start context whose size is limited, so it stays short.
const (
	latestSessionLines = 60
	relatedNotes       = 5
)

// Env is what the session hooks need from their surroundings.
type Env struct {
	Finder compartment.Finder
	// NewSearcher returns the searcher for a compartment's vault.
	NewSearcher func(compartment.Manifest) search.Searcher
	// WorkingDir stands in for the session's folder when Claude Code does not send one.
	WorkingDir string
}

// startInput is what Claude Code sends the hook on stdin.
type startInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	// Source is startup, resume, clear or compact.
	Source string `json:"source"`
}

// SessionStart prints the compartment's context, so the session starts where the last one
// stopped. It prints nothing outside compartments, and only a warning in a folder whose
// compartment keeps its brain to its own profile.
func SessionStart(ctx context.Context, env Env, stdin io.Reader, out io.Writer) error {
	return printStart(ctx, env, readStartInput(stdin, env.WorkingDir), out)
}

func printStart(ctx context.Context, env Env, input startInput, out io.Writer) error {
	session, err := env.Finder.Session(input.Cwd)
	var guarded *compartment.GuardedError
	switch {
	case errors.As(err, &guarded):
		return texts.ExecuteTemplate(out, "wrong-profile.md", map[string]string{"Name": guarded.Name, "Profile": env.Finder.ActiveConfigDir()})
	case errors.Is(err, compartment.ErrNoCompartment):
		return nil
	case err != nil:
		return err
	}
	v := vault.New(session.Vault)
	if !v.Available() {
		return printVaultMissing(out, session)
	}
	start := startContext{out: out, input: input, session: session, vault: v, finder: env.Finder}
	if input.Source == "compact" {
		return start.afterCompaction()
	}
	return start.fresh(ctx, env.NewSearcher(session.Manifest))
}

// startContext writes the context for one session.
type startContext struct {
	out     io.Writer
	input   startInput
	session compartment.Session
	vault   vault.Vault
	finder  compartment.Finder
}

// fresh is the context for a session that starts, resumes or follows a /clear: the vault is
// pulled first, so the notes are current.
func (s startContext) fresh(ctx context.Context, searcher search.Searcher) error {
	steps := []func() error{
		s.header,
		func() error { return s.pull(ctx) },
		func() error { return s.pendingProposals(ctx) },
		s.topOfMind,
		s.mail,
		func() error { return s.previousSession(ctx) },
		func() error { return s.relatedNotes(ctx, searcher) },
		s.rules,
	}
	return runSteps(steps)
}

// afterCompaction is the context after a compaction: the conversation has lost detail, but the
// session note written as the work went on has not. The vault is not pulled, because the session
// is still running on it.
func (s startContext) afterCompaction() error {
	return runSteps([]func() error{s.header, s.ownNote, s.topOfMind, s.rules})
}

func (s startContext) header() error {
	sessionID := s.input.SessionID
	if sessionID == "" {
		sessionID = "unknown"
	}
	s.printf("# Brain: %s\n\nVault: %s\nSession id: %s\n\n", s.session.Name, s.session.Vault, sessionID)
	if s.session.LoadedBy == compartment.LoadedByFolder {
		s.printf("Loaded because this session started in a folder of this compartment; the profile in use is\n")
		s.printf("%s. The `brain` command finds this compartment from the folder as well.\n\n", s.finder.ActiveConfigDir())
	}
	return nil
}

func (s startContext) pull(ctx context.Context) error {
	if err := s.vault.Pull(ctx); err != nil {
		s.printf("Brain vault could not be updated from its remote (offline, or diverged from it).\n")
		s.printf("The notes below may be stale; tell the user if the vault needs a manual `git pull`.\n\n")
	}
	return nil
}

// pendingProposals lists the session branches not merged yet, in vaults that sync with pull
// requests, after deleting the merged ones. Their notes are not in the working tree, so the
// session is told where they are.
func (s startContext) pendingProposals(ctx context.Context) error {
	if !s.session.Sync.UsesPullRequests() {
		return nil
	}
	// A branch that cannot be deleted now is deleted at a later start; it is not worth a notice.
	_ = s.vault.DeleteMergedProposals(ctx)
	pending, err := s.vault.PendingProposals(ctx)
	if err != nil || len(pending) == 0 {
		return err
	}
	s.printf("## Brain pull requests not merged yet\n\n")
	for _, branch := range pending {
		s.printf("- %s\n", branch)
	}
	s.printf("\nTheir notes are not in the context below; read one with `git -C %s show <branch>`.\n\n", s.session.Vault)
	return nil
}

func (s startContext) topOfMind() error {
	content, err := os.ReadFile(filepath.Join(s.session.Vault, "00-home", "top-of-mind.md"))
	if err != nil {
		return err
	}
	s.printf("## Top of mind\n\n%s\n", content)
	return nil
}

// mail lists what waits in the inbox to be filed and in the outbox for the user, so neither
// depends on someone remembering it. Empty folders print nothing.
func (s startContext) mail() error {
	inbox, err := s.vault.InboxItems()
	if err != nil {
		return err
	}
	if len(inbox) > 0 {
		s.printf("## Inbox: not filed yet\n\n")
		for _, item := range inbox {
			s.printf("- inbox/%s\n", item)
		}
		s.printf("\nFile these with the `brain-handoff` skill when the user asks or the session has room.\n\n")
	}
	outbox, err := s.vault.OutboxItems()
	if err != nil {
		return err
	}
	if len(outbox) > 0 {
		s.printf("## Outbox: waiting for the user\n\n")
		for _, item := range outbox {
			s.printf("- outbox/%s (to %s, %s)\n", item.Name, orUnknown(item.To), orUnknown(item.Status))
		}
		s.printf("\nNothing here leaves without the user; see the `brain-handoff` skill.\n\n")
	}
	return nil
}

// previousSession prints the note to continue from: after /clear the cleared session's note in
// full, otherwise the start of the latest note.
func (s startContext) previousSession(ctx context.Context) error {
	if s.input.Source == "clear" {
		return s.clearedNote(ctx)
	}
	note, found, err := s.vault.LatestSessionNote()
	if err != nil || !found {
		return err
	}
	head, err := firstLines(note, latestSessionLines)
	if err != nil {
		return err
	}
	s.printf("## Latest session note (%s)\n\n%s\n", filepath.Base(note), head)
	return nil
}

// clearedNote prints the note of the session that /clear ended (the end hook has already run).
// In a vault that syncs with pull requests it is on the newest session branch.
func (s startContext) clearedNote(ctx context.Context) error {
	s.printf("## Previous session (cleared)\n\n")
	s.printf("The user cleared the conversation to continue the work with a fresh context. Continue from\n")
	s.printf("the note below; start a new note for this session that links it.\n\n")
	if s.session.Sync == compartment.SyncPR {
		proposed, found, err := s.vault.NewestProposedNote(ctx)
		if err != nil {
			return err
		}
		if found {
			s.printf("### %s (on branch %s)\n\n%s\n", filepath.Base(proposed.Path), proposed.Branch, proposed.Content)
			return nil
		}
	}
	note, found, err := s.vault.ChangedLastSessionNote()
	if err != nil || !found {
		return err
	}
	return s.printNote("### %s\n\n", note)
}

// ownNote prints this session's own note in full after a compaction, or else the note changed
// last, so the work continues from the note rather than from memory.
func (s startContext) ownNote() error {
	s.printf("The conversation was compacted. Continue from the session note below and the vault, not\n")
	s.printf("from what you remember, and keep updating that note.\n\n")
	note, found, err := s.vault.SessionNoteFor(s.input.SessionID)
	if err != nil {
		return err
	}
	if !found {
		if note, found, err = s.vault.ChangedLastSessionNote(); err != nil || !found {
			return err
		}
	}
	return s.printNote("## This session's note (%s)\n\n", note)
}

// relatedNotes searches the vault for the name of the folder the session started in.
func (s startContext) relatedNotes(ctx context.Context, searcher search.Searcher) error {
	topic := filepath.Base(s.input.Cwd)
	var hits strings.Builder
	// A failed search leaves out a section the session can do without.
	if err := searcher.Search(ctx, &hits, topic, relatedNotes); err != nil || hits.Len() == 0 {
		return nil
	}
	s.printf("## Notes related to '%s'\n\n%s\n\n", topic, strings.TrimRight(hits.String(), "\n"))
	return nil
}

func (s startContext) rules() error {
	flowRules, err := flow.Rules(s.session.Name, s.session.Kind)
	if err != nil {
		return err
	}
	return texts.ExecuteTemplate(s.out, "rules.md", map[string]any{
		"Vault":     s.session.Vault,
		"FlowRules": flowRules,
		// Nobody reviews what an automerge vault receives, so the session asks first.
		"AskBeforeNoting": s.session.Sync == compartment.SyncAutomerge,
	})
}

// printNote prints a heading naming the note, then the whole note.
func (s startContext) printNote(heading, note string) error {
	content, err := os.ReadFile(note)
	if err != nil {
		return err
	}
	s.printf(heading, filepath.Base(note))
	s.printf("%s\n", content)
	return nil
}

// printf writes to the hook's output. An error writing to Claude Code's pipe cannot be reported
// anywhere useful, so it is not returned.
func (s startContext) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.out, format, args...)
}

func printVaultMissing(out io.Writer, session compartment.Session) error {
	_, err := fmt.Fprintf(out, "Brain '%s': vault not reachable at %s (not cloned yet, or on a drive that is not mounted).\n"+
		"No brain context was loaded. Do not write session notes anywhere else.\n", session.Name, session.Vault)
	return err
}

// readStartInput reads the hook's JSON input. Input that is missing or cannot be read leaves the
// fields empty, so the session still gets its context.
func readStartInput(stdin io.Reader, workingDir string) startInput {
	var input startInput
	_ = json.NewDecoder(stdin).Decode(&input)
	if input.Cwd == "" {
		input.Cwd = workingDir
	}
	return input
}

// firstLines returns the first n lines of a file, each with its line ending, as head -n does.
func firstLines(path string, n int) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	// Opened only for reading, so an error from Close loses nothing.
	defer func() { _ = file.Close() }()
	reader := bufio.NewReader(file)
	var head strings.Builder
	for i := 0; i < n; i++ {
		line, err := reader.ReadString('\n')
		head.WriteString(line)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return head.String(), nil
}

// orUnknown stands in for a frontmatter value that is missing.
func orUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

func runSteps(steps []func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
