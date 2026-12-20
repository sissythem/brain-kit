package vault

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Several sessions can write to one vault at once. Each session claims the files it changes, so
// its end hook commits only those and leaves another session's work in the working tree for that
// session to commit. Claims live under the repository's git directory, so they are never committed.

// liveClaimAge is how long a session's claims count as live after its last write. A session that
// crashed never removes its claims; after this long they no longer hold back unclaimed changes.
const liveClaimAge = 12 * time.Hour

// Claim records that sessionID changed paths. A path outside the vault is ignored, so a hook can
// pass every path a tool wrote. Paths may be absolute or relative to the vault.
func (v Vault) Claim(ctx context.Context, sessionID string, paths ...string) error {
	var relative []string
	for _, path := range paths {
		if rel, ok := v.relative(path); ok {
			relative = append(relative, rel)
		}
	}
	if len(relative) == 0 {
		return nil
	}
	file, err := v.claimsFile(ctx, sessionID, "")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(strings.Join(relative, "\n") + "\n")
	return errors.Join(writeErr, f.Close())
}

// RecordBeforeShell remembers what every changed file in the vault holds before a shell command
// runs, so ClaimShellChanges can claim what the command changed. A shell command names no files,
// so comparing the vault before and after it is the only way to know what it wrote.
func (v Vault) RecordBeforeShell(ctx context.Context, sessionID string) error {
	state, err := v.changedFileState(ctx)
	if err != nil {
		return err
	}
	file, err := v.claimsFile(ctx, sessionID, ".before")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

// ClaimShellChanges claims every file whose content differs from what RecordBeforeShell saw. A
// file another session writes while the command runs is claimed too; that rare case costs only
// that the file is committed by whichever session ends first.
func (v Vault) ClaimShellChanges(ctx context.Context, sessionID string) error {
	file, err := v.claimsFile(ctx, sessionID, ".before")
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var before map[string]string
	if err := json.Unmarshal(data, &before); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	after, err := v.changedFileState(ctx)
	if err != nil {
		return err
	}
	var changed []string
	for path, content := range after {
		if before[path] != content {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, still := after[path]; !still {
			changed = append(changed, path) // changed back to what is committed
		}
	}
	slices.Sort(changed)
	return errors.Join(v.Claim(ctx, sessionID, changed...), os.Remove(file))
}

// Release forgets sessionID's claims, once what it claimed is committed.
func (v Vault) Release(ctx context.Context, sessionID string) error {
	var errs []error
	for _, suffix := range []string{"", ".before"} {
		file, err := v.claimsFile(ctx, sessionID, suffix)
		if err != nil {
			return err
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// sessionChanges returns the changed files sessionID should commit: those it claimed, and,
// when no other session holds live claims, the changed files nobody claimed (such as edits made
// outside Claude Code) that are not already waiting in a session branch.
func (v Vault) sessionChanges(ctx context.Context, sessionID string) ([]string, error) {
	changed, err := v.changedFileState(ctx)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	claims, err := v.allClaims(ctx)
	if err != nil {
		return nil, err
	}
	othersLive := false
	claimedByOthers := map[string]bool{}
	for _, c := range claims {
		if c.session == sessionID {
			continue
		}
		if v.now().Sub(c.modified) < liveClaimAge {
			othersLive = true
		}
		for _, path := range c.paths {
			claimedByOthers[path] = true
		}
	}
	mine := map[string]bool{}
	for _, c := range claims {
		if c.session == sessionID {
			for _, path := range c.paths {
				mine[path] = true
			}
		}
	}
	var paths []string
	for path, content := range changed {
		switch {
		case mine[path]:
			paths = append(paths, path)
		case othersLive || claimedByOthers[path]:
			continue
		default:
			proposed, err := v.alreadyProposed(ctx, path, content)
			if err != nil {
				return nil, err
			}
			if !proposed {
				paths = append(paths, path)
			}
		}
	}
	slices.Sort(paths)
	return paths, nil
}

// alreadyProposed reports whether a session branch already holds path with this content, so a
// change waiting for its pull request is not proposed again by the next session that ends.
func (v Vault) alreadyProposed(ctx context.Context, path, content string) (bool, error) {
	branches, err := v.PendingProposals(ctx)
	if err != nil {
		return false, err
	}
	for _, branch := range branches {
		blob, err := v.git(ctx, "rev-parse", "--quiet", "--verify", branch+":"+path)
		switch {
		case content == deleted && err != nil:
			return true, nil // the branch deletes it too
		case content != deleted && err == nil && strings.TrimSpace(blob) == content:
			return true, nil
		}
	}
	return false, nil
}

// deleted stands for the content of a file that is gone from the working tree.
const deleted = "deleted"

// changedFileState maps every file that differs from the last commit, tracked or not, to its blob
// id in the working tree, or to deleted.
func (v Vault) changedFileState(ctx context.Context) (map[string]string, error) {
	out, err := v.git(ctx, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	state := map[string]string{}
	var present []string
	for entry := range strings.SplitSeq(out, "\x00") {
		if len(entry) < 4 {
			continue
		}
		path := entry[3:]
		if _, err := os.Lstat(filepath.Join(v.dir, path)); err != nil {
			state[path] = deleted
			continue
		}
		present = append(present, path)
	}
	if len(present) == 0 {
		return state, nil
	}
	hashes, err := v.git(ctx, append([]string{"hash-object", "--"}, present...)...)
	if err != nil {
		return nil, err
	}
	for i, hash := range nonEmptyLines(hashes) {
		state[present[i]] = hash
	}
	return state, nil
}

// sessionClaims is what one session's claims file holds.
type sessionClaims struct {
	session  string
	paths    []string
	modified time.Time
}

func (v Vault) allClaims(ctx context.Context) ([]sessionClaims, error) {
	dir, err := v.claimsDir(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var claims []sessionClaims
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), ".before") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		paths, err := readLines(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		claims = append(claims, sessionClaims{session: entry.Name(), paths: paths, modified: info.ModTime()})
	}
	return claims, nil
}

func (v Vault) claimsDir(ctx context.Context) (string, error) {
	out, err := v.git(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.Join(strings.TrimSpace(out), "brain", "claims"), nil
}

// claimsFile is where sessionID's claims, or with a suffix its other records, are kept. A session
// id is a UUID; anything that could leave the folder is refused.
func (v Vault) claimsFile(ctx context.Context, sessionID, suffix string) (string, error) {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\`) || strings.HasPrefix(sessionID, ".") {
		return "", fmt.Errorf("session id %q cannot name a claims file", sessionID)
	}
	dir, err := v.claimsDir(ctx)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sessionID+suffix), nil
}

// relative returns path relative to the vault, and false when it lies outside it.
func (v Vault) relative(path string) (string, bool) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(v.dir, path)
	}
	root := resolvePath(v.dir)
	rel, err := filepath.Rel(root, resolvePath(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// resolvePath follows symlinks in the part of path that exists, so a vault reached through a link
// and a file named by its real path compare equal, even when the file itself was deleted.
func resolvePath(path string) string {
	path = filepath.Clean(path)
	var rest []string
	for {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Join(append([]string{path}, rest...)...)
		}
		rest = append([]string{filepath.Base(path)}, rest...)
		path = parent
	}
}

func readLines(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}
