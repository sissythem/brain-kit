package worker

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// state is what a worker's tmux session shows right now. It is read from tmux each time and never
// stored, so it cannot disagree with tmux.
type state string

const (
	// stateWorking means Claude is busy.
	stateWorking state = "working"
	// stateWaiting means Claude stopped and wants the user: the bell hook put the bell in front of
	// the session's name.
	stateWaiting state = "waiting"
	// stateNeedsTrust means Claude stopped at its folder-trust question, which only a person may
	// answer.
	stateNeedsTrust state = "needs-trust"
	// stateGone means the tmux session has ended.
	stateGone state = "gone"
)

// trustQuestion is the text Claude shows when it asks whether to trust a folder.
const trustQuestion = "trust this folder"

func (w Workers) sessionName(slug string) string {
	return w.cfg.Compartment.TmuxPrefix + slug
}

// liveSession returns a worker's tmux session as it is named right now, with or without the bell,
// and whether it has one.
func (w Workers) liveSession(ctx context.Context, slug string) (string, bool) {
	wanted := w.sessionName(slug)
	for _, session := range sessions(ctx) {
		if strings.TrimPrefix(session, w.cfg.Bell) == wanted {
			return session, true
		}
	}
	return "", false
}

// state reads a worker's state from tmux.
func (w Workers) state(ctx context.Context, slug string) state {
	session, ok := w.liveSession(ctx, slug)
	switch {
	case !ok:
		return stateGone
	case showsTrustQuestion(ctx, session):
		return stateNeedsTrust
	case strings.HasPrefix(session, w.cfg.Bell):
		return stateWaiting
	}
	return stateWorking
}

// requireLiveSession returns a worker's tmux session, or an error that says how to bring it back.
func (w Workers) requireLiveSession(ctx context.Context, slug string) (string, error) {
	session, ok := w.liveSession(ctx, slug)
	if !ok {
		return "", fmt.Errorf("worker %s has no running tmux session (try: brain worker revive)", slug)
	}
	return session, nil
}

// openSession starts a detached tmux session for a worker that runs Claude, through the launcher,
// with claudeArgs. The launcher is `brain run <name>`, so the worker gets the compartment's
// profile and environment file.
func (w Workers) openSession(ctx context.Context, rec record, claudeArgs ...string) error {
	args := []string{"new-session", "-d", "-s", w.sessionName(rec.Slug), "-c", rec.Dir,
		"-e", "CLAUDE_CONFIG_DIR=" + w.cfg.Compartment.ConfigDir, "--"}
	args = append(append(args, w.cfg.Launcher...), claudeArgs...)
	if err := runTmux(ctx, args...); err != nil {
		return fmt.Errorf("starting the tmux session for worker %s: %w", rec.Slug, err)
	}
	return nil
}

// sessions lists the tmux sessions by name. tmux fails when no server is running, which means
// there are no sessions, so a failure is an empty list.
func sessions(ctx context.Context) []string {
	out, err := exec.CommandContext(ctx, "tmux", "list-sessions", "-F", "#S").Output()
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// showsTrustQuestion says whether a session's terminal shows Claude's folder-trust question. A
// session that cannot be read does not show it.
func showsTrustQuestion(ctx context.Context, session string) bool {
	screen, err := capturePane(ctx, session)
	return err == nil && strings.Contains(screen, trustQuestion)
}

// capturePane returns what a session's current pane shows.
func capturePane(ctx context.Context, session string) (string, error) {
	out, err := exec.CommandContext(ctx, "tmux", "capture-pane", "-p", "-t", paneTarget(session)).Output()
	if err != nil {
		return "", fmt.Errorf("reading the terminal of tmux session %s: %w", session, err)
	}
	return string(out), nil
}

// runTmux runs one tmux command, with what tmux printed on failure in the error.
func runTmux(ctx context.Context, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "tmux", args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tmux %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// sessionTarget names a session exactly: without the "=", tmux also matches a session whose name
// only starts with it.
func sessionTarget(session string) string {
	return "=" + session
}

// paneTarget names the current pane of exactly that session.
func paneTarget(session string) string {
	return "=" + session + ":"
}
