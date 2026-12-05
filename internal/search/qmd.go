package search

import (
	"os"
	"os/exec"
	"path/filepath"
)

// FindQMD returns the path to qmd, or "" when it is not installed. Hooks do not get the
// interactive PATH, so besides override ($BRAIN_QMD) and PATH it looks in two usual user install
// folders.
func FindQMD(override, home string) string {
	candidates := []string{override}
	if path, err := exec.LookPath("qmd"); err == nil {
		candidates = append(candidates, path)
	}
	candidates = append(candidates,
		filepath.Join(home, ".npm-global", "bin", "qmd"),
		filepath.Join(home, ".local", "bin", "qmd"),
	)
	for _, candidate := range candidates {
		if isExecutable(candidate) {
			return candidate
		}
	}
	return ""
}

func isExecutable(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}
