package vault

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Snapshot commits every change in the vault, dated, when there is any.
func (v Vault) Snapshot(ctx context.Context) error {
	changed, err := v.stageAll(ctx)
	if err != nil || !changed {
		return err
	}
	_, err = v.git(ctx, "commit", "-q", "-m", "chore: session snapshot "+v.now().Format("2006-01-02 15:04"))
	return err
}

// Push pushes the vault's branch to its remote, within the remote time limit. A vault without a
// remote has nothing to push.
func (v Vault) Push(ctx context.Context) error {
	hasRemote, err := v.hasRemote(ctx)
	if err != nil || !hasRemote {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	if _, err := v.git(ctx, "push", "--quiet"); err != nil {
		return fmt.Errorf("vault not pushed (offline?); the next session end retries: %w", err)
	}
	return nil
}

// Propose commits the session's changes on a new session branch, pushes it and opens a pull
// request against the branch the vault was on, then returns to that branch so the next session
// starts from it. Without changes it does nothing. The commit is kept even when the push or the
// pull request fails; the error says what to do by hand.
func (v Vault) Propose(ctx context.Context) error {
	changed, err := v.stageAll(ctx)
	if err != nil || !changed {
		return err
	}
	base, err := v.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	base = strings.TrimSpace(base)
	branch := SessionBranchPrefix + v.now().Format("20060102-150405")
	if _, err := v.git(ctx, "switch", "-q", "-c", branch); err != nil {
		return err
	}
	_, commitErr := v.git(ctx, "commit", "-q", "-m", "docs: session notes "+v.now().Format("2006-01-02 15:04"))
	var shareErr error
	if commitErr == nil {
		shareErr = v.share(ctx, base, branch)
	}
	if _, err := v.git(ctx, "switch", "-q", base); err != nil {
		return err
	}
	if commitErr != nil {
		return commitErr
	}
	return shareErr
}

// share pushes a session branch and opens its pull request.
func (v Vault) share(ctx context.Context, base, branch string) error {
	remote, err := v.git(ctx, "remote")
	remote = firstLine(remote)
	if err != nil || remote == "" {
		return fmt.Errorf("vault branch %s not pushed (no remote); push it and open a pull request by hand", branch)
	}
	pushCtx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	if _, err := v.git(pushCtx, "push", "--quiet", "-u", remote, branch); err != nil {
		return fmt.Errorf("vault branch %s not pushed (offline?); push it and open a pull request by hand: %w", branch, err)
	}
	return v.openPullRequest(ctx, base, branch)
}

func (v Vault) openPullRequest(ctx context.Context, base, branch string) error {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return fmt.Errorf("gh not found; open a pull request for %s by hand", branch)
	}
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gh, "pr", "create", "--base", base, "--head", branch, "--fill")
	cmd.Dir = v.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not open a pull request for %s; open it by hand: %w: %s", branch, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// stageAll stages every change and reports whether anything is staged.
func (v Vault) stageAll(ctx context.Context) (bool, error) {
	if _, err := v.git(ctx, "add", "-A"); err != nil {
		return false, err
	}
	err := exec.CommandContext(ctx, "git", "-C", v.dir, "diff", "--cached", "--quiet").Run()
	if err == nil {
		return false, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return true, nil
	}
	return false, fmt.Errorf("git diff: %w", err)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}
