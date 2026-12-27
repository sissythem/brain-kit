package vault

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Snapshot commits, dated, the changes that belong to sessionID (see sessionChanges) on the
// vault's branch, and then forgets the session's claims. Other sessions' changes stay in the
// working tree, uncommitted.
func (v Vault) Snapshot(ctx context.Context, sessionID string) error {
	paths, err := v.sessionChanges(ctx, sessionID)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return v.Release(ctx, sessionID)
	}
	head, _ := v.git(ctx, "rev-parse", "--quiet", "--verify", "HEAD^{commit}")
	head = strings.TrimSpace(head)
	commit, err := v.commitPaths(ctx, head, paths, "chore: session snapshot "+v.now().Format("2006-01-02 15:04"))
	if err != nil {
		return err
	}
	if commit != "" {
		// The old value makes this fail, rather than drop a commit, if another session's end moved
		// the branch since HEAD was read; this session's files then wait for the next end.
		if _, err := v.git(ctx, "update-ref", "-m", "brain: session snapshot", "HEAD", commit, head); err != nil {
			return err
		}
	}
	releaseErr := v.Release(ctx, sessionID)
	// The index still holds the old commit's version of these paths; bring it in line. The commit
	// has landed either way, so a failure here only leaves `git status` showing them as staged.
	if _, err := v.git(ctx, append([]string{"--literal-pathspecs", "reset", "-q", "--"}, paths...)...); err != nil {
		return errors.Join(releaseErr, fmt.Errorf("committed, but the index was not refreshed: %w", err))
	}
	return releaseErr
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

// Propose commits the changes that belong to sessionID (see sessionChanges) on a session branch,
// pushes it and opens a pull request against the branch the vault is on, then forgets the
// session's claims. When a pending session branch already holds one of the files (the session
// edited a note it proposed before, or continues one that was cleared), the commit is added to
// that branch and its pull request, so two pull requests never change the same file. It returns
// the branch, or "" when there was nothing to propose. It never
// switches branch or touches the working tree; once the pull request is merged, the next pull finds
// the changes already committed. The branch is kept even when the push or the pull request fails;
// the error says what to do by hand.
func (v Vault) Propose(ctx context.Context, sessionID string) (string, error) {
	paths, err := v.sessionChanges(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", v.Release(ctx, sessionID)
	}
	base, err := v.git(ctx, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	base = strings.TrimSpace(base)
	branch, err := v.pendingBranchHolding(ctx, paths)
	if err != nil {
		return "", err
	}
	newBranch := branch == ""
	parent := "HEAD"
	if newBranch {
		branch = SessionBranchPrefix + v.now().Format("20060102-150405") + "-" + shortID(sessionID)
	} else {
		parent = "refs/heads/" + branch
	}
	parentID, _ := v.git(ctx, "rev-parse", "--quiet", "--verify", parent+"^{commit}")
	parentID = strings.TrimSpace(parentID)
	commit, err := v.commitPaths(ctx, parentID, paths, "docs: session notes "+v.now().Format("2006-01-02 15:04"))
	if err != nil {
		return "", err
	}
	if commit == "" {
		return "", v.Release(ctx, sessionID)
	}
	if newBranch {
		_, err = v.git(ctx, "branch", "-q", branch, commit)
	} else {
		_, err = v.git(ctx, "update-ref", "refs/heads/"+branch, commit, parentID)
	}
	if err != nil {
		return "", err
	}
	// The commit is on a branch now, so the claims have done their job even if sharing fails.
	return branch, errors.Join(v.Release(ctx, sessionID), v.share(ctx, base, branch, newBranch))
}

// ProposeAndMerge proposes the session's changes as Propose does, merges the pull request and
// pulls, which leaves the vault on its branch with nothing of this session's left to commit and no
// session branch behind. A pull request that cannot be merged stays open, and the error says so.
func (v Vault) ProposeAndMerge(ctx context.Context, sessionID string) error {
	branch, err := v.Propose(ctx, sessionID)
	if err != nil || branch == "" {
		return err
	}
	mergeCtx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	if out, err := v.gh(mergeCtx, "pr", "merge", branch, "--squash", "--delete-branch"); err != nil {
		return fmt.Errorf("could not merge the pull request for %s; merge it by hand: %w: %s", branch, err, out)
	}
	if err := v.Pull(ctx); err != nil {
		return fmt.Errorf("%s is merged but the vault was not pulled; the next session start retries: %w", branch, err)
	}
	return v.DeleteMergedProposals(ctx)
}

// pendingBranchHolding returns the newest pending session branch that changes one of paths, or "".
func (v Vault) pendingBranchHolding(ctx context.Context, paths []string) (string, error) {
	branches, err := v.PendingProposals(ctx)
	if err != nil {
		return "", err
	}
	slices.Sort(branches)
	slices.Reverse(branches)
	for _, branch := range branches {
		out, err := v.git(ctx, append([]string{"--literal-pathspecs", "diff", "--name-only", "HEAD..." + branch, "--"}, paths...)...)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(out) != "" {
			return branch, nil
		}
	}
	return "", nil
}

// shortID is the start of a session id, enough to keep two sessions that end in the same second
// on branches of their own.
func shortID(sessionID string) string {
	id := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, sessionID)
	if len(id) > 8 {
		id = id[:8]
	}
	if id == "" {
		return "nosession"
	}
	return id
}

// commitPaths makes a commit on top of parent (no parent when it is "") holding paths as they are
// in the working tree, and returns its id, or "" when that changes nothing. It builds the commit
// in an index of its own, so the vault's index, branch and working tree are left alone. Paths are
// literal: a file named n*.md stages that file, not every match.
func (v Vault) commitPaths(ctx context.Context, parent string, paths []string, message string) (string, error) {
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

	readTree := []string{"read-tree", "--empty"}
	if parent != "" {
		readTree = []string{"read-tree", parent}
	}
	if _, err := v.gitWith(ctx, env, readTree...); err != nil {
		return "", err
	}
	if _, err := v.gitWith(ctx, env, append([]string{"--literal-pathspecs", "add", "-A", "--"}, paths...)...); err != nil {
		return "", err
	}
	tree, err := v.gitWith(ctx, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSpace(tree)
	commitTree := []string{"commit-tree", tree, "-m", message}
	if parent != "" {
		parentTree, err := v.git(ctx, "rev-parse", parent+"^{tree}")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(parentTree) == tree {
			return "", nil
		}
		commitTree = append(commitTree, "-p", parent)
	}
	commit, err := v.git(ctx, commitTree...)
	return strings.TrimSpace(commit), err
}

// share pushes a session branch and, for a new one, opens its pull request.
func (v Vault) share(ctx context.Context, base, branch string, newBranch bool) error {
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
	if !newBranch {
		return nil // its pull request is already open and now holds the new commit
	}
	return v.openPullRequest(ctx, base, branch)
}

func (v Vault) openPullRequest(ctx context.Context, base, branch string) error {
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	if out, err := v.gh(ctx, "pr", "create", "--base", base, "--head", branch, "--fill"); err != nil {
		return fmt.Errorf("could not open a pull request for %s; open it by hand: %w: %s", branch, err, out)
	}
	return nil
}

// gh runs GitHub's CLI in the vault and returns what it printed.
func (v Vault) gh(ctx context.Context, args ...string) (string, error) {
	path, err := exec.LookPath("gh")
	if err != nil {
		return "", errors.New("gh not found")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = v.dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}
