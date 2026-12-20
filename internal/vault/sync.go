package vault

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Snapshot commits, dated, the changes that belong to sessionID (see sessionChanges) on the
// vault's branch. Other sessions' changes stay in the working tree, uncommitted.
func (v Vault) Snapshot(ctx context.Context, sessionID string) error {
	paths, err := v.sessionChanges(ctx, sessionID)
	if err != nil || len(paths) == 0 {
		return err
	}
	commit, err := v.commitPaths(ctx, paths, "chore: session snapshot "+v.now().Format("2006-01-02 15:04"))
	if err != nil || commit == "" {
		return err
	}
	if _, err := v.git(ctx, "update-ref", "-m", "brain: session snapshot", "HEAD", commit); err != nil {
		return err
	}
	// The index still holds the old commit's version of these paths; bring it in line.
	_, err = v.git(ctx, append([]string{"reset", "-q", "--"}, paths...)...)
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

// Propose commits the changes that belong to sessionID (see sessionChanges) on a new session
// branch, pushes it and opens a pull request against the branch the vault is on. It never switches
// branch or touches the working tree, so the changes stay where the session and any other session
// left them; once the pull request is merged, the next pull finds them already committed. Without
// changes it does nothing. The branch is kept even when the push or the pull request fails; the
// error says what to do by hand.
func (v Vault) Propose(ctx context.Context, sessionID string) error {
	paths, err := v.sessionChanges(ctx, sessionID)
	if err != nil || len(paths) == 0 {
		return err
	}
	base, err := v.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	base = strings.TrimSpace(base)
	commit, err := v.commitPaths(ctx, paths, "docs: session notes "+v.now().Format("2006-01-02 15:04"))
	if err != nil || commit == "" {
		return err
	}
	branch := SessionBranchPrefix + v.now().Format("20060102-150405")
	if _, err := v.git(ctx, "branch", "-q", branch, commit); err != nil {
		return err
	}
	return v.share(ctx, base, branch)
}

// commitPaths makes a commit on top of HEAD holding paths as they are in the working tree, and
// returns its id, or "" when that changes nothing. It builds the commit in an index of its own,
// so the vault's index, branch and working tree are left alone.
func (v Vault) commitPaths(ctx context.Context, paths []string, message string) (string, error) {
	gitDir, err := v.git(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	index, err := os.CreateTemp(strings.TrimSpace(gitDir), "brain-index-")
	if err != nil {
		return "", err
	}
	indexPath := index.Name()
	_ = index.Close()
	defer func() { _ = os.Remove(indexPath) }()
	env := []string{"GIT_INDEX_FILE=" + indexPath}

	head, headErr := v.git(ctx, "rev-parse", "--quiet", "--verify", "HEAD^{commit}")
	head = strings.TrimSpace(head)
	readTree := []string{"read-tree", "--empty"}
	if headErr == nil {
		readTree = []string{"read-tree", head}
	}
	if _, err := v.gitWith(ctx, env, readTree...); err != nil {
		return "", err
	}
	if _, err := v.gitWith(ctx, env, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return "", err
	}
	tree, err := v.gitWith(ctx, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSpace(tree)
	commitTree := []string{"commit-tree", tree, "-m", message}
	if headErr == nil {
		headTree, err := v.git(ctx, "rev-parse", head+"^{tree}")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(headTree) == tree {
			return "", nil
		}
		commitTree = append(commitTree, "-p", head)
	}
	commit, err := v.git(ctx, commitTree...)
	return strings.TrimSpace(commit), err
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

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}
