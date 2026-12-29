package worker

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Agent is the command-line agent a worker's session runs.
type Agent string

const (
	AgentClaude Agent = "claude"
	AgentLumo   Agent = "lumo"
)

// FindAgent returns the agent installed on this machine: Claude Code, or else Lumo Code.
func FindAgent() (Agent, error) {
	for _, agent := range []Agent{AgentClaude, AgentLumo} {
		if _, err := exec.LookPath(string(agent)); err == nil {
			return agent, nil
		}
	}
	return "", errors.New("neither claude nor lumo is on PATH; install one of them")
}

// startArgs are the agent's arguments for a new conversation. Lumo Code chooses its own session
// ids, so its session gets a name that resumeArgs can find again.
func (a Agent) startArgs(rec record, prompt string) []string {
	if a == AgentLumo {
		return []string{"--name", lumoSessionName(rec), prompt}
	}
	args := []string{"--session-id", rec.SessionID, "--name", rec.Slug}
	if rec.Worktree {
		args = append(args, "--worktree", rec.Slug)
	}
	return append(args, prompt)
}

// resumeArgs are the agent's arguments to reopen the conversation startArgs began.
func (a Agent) resumeArgs(rec record) []string {
	if a == AgentLumo {
		return []string{"--resume", lumoSessionName(rec)}
	}
	return []string{"--resume", rec.SessionID}
}

// lumoSessionName is unique per start, so a slug used again does not resume the older worker.
func lumoSessionName(rec record) string {
	id, _, _ := strings.Cut(rec.SessionID, "-")
	return rec.Slug + "-" + id
}

// addWorktree creates a git worktree for a worker next to the repository that holds dir, so it is
// in the same code root, and returns its folder. Claude Code does this itself; Lumo Code does not.
func addWorktree(ctx context.Context, dir, slug string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("--worktree needs a git repository, and %s is not in one: %w", dir, err)
	}
	path := strings.TrimSpace(string(out)) + "-" + slug
	add := exec.CommandContext(ctx, "git", "-C", dir, "worktree", "add", "-q", "-b", "worktree-"+slug, path)
	if out, err := add.CombinedOutput(); err != nil {
		return "", fmt.Errorf("creating the worktree %s: %w: %s", path, err, strings.TrimSpace(string(out)))
	}
	return filepath.Clean(path), nil
}
