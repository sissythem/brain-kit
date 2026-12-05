// Package hook implements the Claude Code hooks that brain-kit installs. A hook never fails the
// session it runs in: what goes wrong is reported in its output, and the hook exits 0.
package hook

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Bell is put in front of a tmux session's name while Claude waits for the user, so the session
// list shows who needs attention.
const Bell = "🔔 "

// MarkWaiting puts the bell in front of the current tmux session's name, once. Outside tmux it
// does nothing.
func MarkWaiting(ctx context.Context, insideTmux bool) error {
	if !insideTmux {
		return nil
	}
	session, err := currentSession(ctx)
	if err != nil || strings.HasPrefix(session, Bell) {
		return err
	}
	return renameSession(ctx, Bell+session)
}

// ClearWaiting takes the bell off the current tmux session's name, when it has one. Outside tmux
// it does nothing.
func ClearWaiting(ctx context.Context, insideTmux bool) error {
	if !insideTmux {
		return nil
	}
	session, err := currentSession(ctx)
	if err != nil {
		return err
	}
	name, belled := strings.CutPrefix(session, Bell)
	if !belled {
		return nil
	}
	return renameSession(ctx, name)
}

func currentSession(ctx context.Context) (string, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#S")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("reading the tmux session name: %w", err)
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

func renameSession(ctx context.Context, name string) error {
	if err := exec.CommandContext(ctx, "tmux", "rename-session", "--", name).Run(); err != nil {
		return fmt.Errorf("renaming the tmux session: %w", err)
	}
	return nil
}
