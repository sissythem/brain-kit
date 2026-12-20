// Package vault works with a compartment's vault: syncing it with its git remote, the session
// branches proposed as pull requests, its session notes, and what waits in its inbox and outbox.
// Talking to the remote is never fatal, so a session can start and end offline.
package vault

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Vault is one compartment's vault, a git repository of markdown notes.
type Vault struct {
	dir string
	// now dates snapshot commits and names session branches.
	now func() time.Time
}

// SessionBranchPrefix starts the name of every branch that proposes a session's notes as a pull
// request, in vaults that sync with pull requests.
const SessionBranchPrefix = "brain/session-"

// remoteTimeout limits each operation that talks to the remote, so an unreachable remote delays
// a session start by seconds, not minutes.
const remoteTimeout = 8 * time.Second

// New returns the vault in dir.
func New(dir string) Vault {
	return Vault{dir: dir, now: time.Now}
}

// WithClock returns the vault with now as its clock, for tests that check dated names.
func (v Vault) WithClock(now func() time.Time) Vault {
	v.now = now
	return v
}

// Dir is the vault's directory.
func (v Vault) Dir() string {
	return v.dir
}

// Available reports whether the vault is there: a vault on a drive that is not mounted, or not
// cloned yet, has no 00-home folder.
func (v Vault) Available() bool {
	info, err := os.Stat(filepath.Join(v.dir, "00-home"))
	return err == nil && info.IsDir()
}

// Pull brings the vault up to date from its remote, keeping local changes. A vault without a
// remote has nothing to pull. When the pull fails, any rebase it started is aborted, so the vault
// is left as it was.
func (v Vault) Pull(ctx context.Context) error {
	hasRemote, err := v.hasRemote(ctx)
	if err != nil || !hasRemote {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	if _, err := v.git(ctx, "fetch", "--quiet", "--prune"); err != nil {
		return err
	}
	if err := v.dropUpstreamCopies(ctx); err != nil {
		return err
	}
	if _, err := v.git(ctx, "pull", "--quiet", "--prune", "--rebase", "--autostash"); err != nil {
		_, _ = v.git(context.WithoutCancel(ctx), "rebase", "--abort")
		return err
	}
	return nil
}

// dropUpstreamCopies undoes local changes the upstream branch already holds, so the pull can bring
// them in as commits. A session's end proposes its files without committing them on the vault's
// branch, so once the pull request is merged the working tree holds the same files uncommitted, and
// git refuses to pull over an untracked file even when it is identical. Only a file whose content
// is exactly what the upstream has is touched; any other local change is left for the pull's
// autostash.
func (v Vault) dropUpstreamCopies(ctx context.Context) error {
	upstream, err := v.git(ctx, "rev-parse", "--quiet", "--verify", "@{upstream}")
	if err != nil {
		return nil // no upstream branch: nothing will be pulled
	}
	upstream = strings.TrimSpace(upstream)
	out, err := v.git(ctx, "diff", "--name-only", "-z", "--no-renames", "HEAD", upstream)
	if err != nil {
		return err
	}
	local, err := v.changedFileState(ctx)
	if err != nil {
		return err
	}
	for path := range strings.SplitSeq(out, "\x00") {
		mine, changed := local[path]
		if path == "" || !changed {
			continue
		}
		theirs, err := v.git(ctx, "rev-parse", "--quiet", "--verify", upstream+":"+path)
		theirs = strings.TrimSpace(theirs)
		if err != nil {
			theirs = deleted
		}
		if mine != theirs {
			continue
		}
		if _, inHead := v.git(ctx, "rev-parse", "--quiet", "--verify", "HEAD:"+path); inHead == nil {
			_, err = v.git(ctx, "--literal-pathspecs", "checkout", "HEAD", "--", path)
		} else {
			_, err = v.git(ctx, "--literal-pathspecs", "rm", "-q", "--cached", "--ignore-unmatch", "--", path)
			if err == nil {
				err = os.Remove(filepath.Join(v.dir, path))
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteMergedProposals deletes the session branches whose remote branch is gone, which is what
// merging their pull request leaves behind.
func (v Vault) DeleteMergedProposals(ctx context.Context) error {
	branches, err := v.sessionBranches(ctx)
	if err != nil {
		return err
	}
	for _, branch := range branches {
		if branch.track != "[gone]" {
			continue
		}
		if _, err := v.git(ctx, "branch", "-q", "-D", branch.name); err != nil {
			return err
		}
	}
	return nil
}

// PendingProposals returns the session branches whose pull request is not merged yet.
func (v Vault) PendingProposals(ctx context.Context) ([]string, error) {
	branches, err := v.sessionBranches(ctx)
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, branch := range branches {
		if branch.track != "[gone]" {
			pending = append(pending, branch.name)
		}
	}
	return pending, nil
}

// sessionBranch is a local session branch and how it tracks its remote branch.
type sessionBranch struct {
	name  string
	track string
}

func (v Vault) sessionBranches(ctx context.Context) ([]sessionBranch, error) {
	out, err := v.git(ctx, "for-each-ref", "--format=%(refname:short) %(upstream:track)", "refs/heads/"+SessionBranchPrefix+"*")
	if err != nil {
		return nil, err
	}
	var branches []sessionBranch
	for _, line := range nonEmptyLines(out) {
		name, track, _ := strings.Cut(line, " ")
		branches = append(branches, sessionBranch{name: name, track: track})
	}
	return branches, nil
}

// hasRemote reports whether the vault has a git remote. A vault folder that is not a git
// repository has none, so a session in it starts without a pull notice.
func (v Vault) hasRemote(ctx context.Context) (bool, error) {
	out, err := v.git(ctx, "remote")
	return err == nil && strings.TrimSpace(out) != "", nil
}

// git runs git in the vault and returns its output. A failure carries git's own message.
func (v Vault) git(ctx context.Context, args ...string) (string, error) {
	return v.gitWith(ctx, nil, args...)
}

// gitWith runs git in the vault with env added to its environment.
func (v Vault) gitWith(ctx context.Context, env []string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", v.dir}, args...)...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func nonEmptyLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
