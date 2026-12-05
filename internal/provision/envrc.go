package provision

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sissythem/brain-kit/internal/compartment"
)

// unsafeInShell are the characters that would end or escape the double-quoted strings .envrc
// writes the config directory into: direnv runs the file as shell, so a quote would break it and
// a dollar sign, a backtick or a backslash could run as code.
const unsafeInShell = "\"$`\\"

// checkEnvrcValue refuses a config directory that cannot go into .envrc safely.
func checkEnvrcValue(configDir string) error {
	if strings.ContainsAny(configDir, unsafeInShell) {
		return fmt.Errorf("--config-dir must not contain \", $, ` or \\, since .envrc holds it: '%s'", configDir)
	}
	return nil
}

// WriteEnvrc writes codeRoot/.envrc, which makes direnv select the compartment's profile and load
// its compartment.env whenever a shell enters the folder, then allows it in direnv when direnv is
// installed. A code root that does not exist, or a .envrc that is not brain-kit's, is reported to
// warnings and left alone.
func WriteEnvrc(codeRoot, configDir, home string, warnings io.Writer) error {
	if info, err := os.Stat(codeRoot); err != nil || !info.IsDir() {
		_, _ = fmt.Fprintf(warnings, "brain: code root %s does not exist, no .envrc written\n", codeRoot)
		return nil
	}
	path := filepath.Join(codeRoot, ".envrc")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil && !bytes.Contains(existing, []byte(compartment.EnvrcMarker)) {
		_, _ = fmt.Fprintf(warnings, "brain: %s exists and is not ours, left untouched\n", path)
		return nil
	}
	if err := os.WriteFile(path, []byte(envrcContent(configDir, home)), 0o644); err != nil {
		return err
	}
	return allowInDirenv(codeRoot)
}

// envrcContent writes the config directory relative to $HOME when it is under it, so the same
// file works wherever the home folder is mounted.
func envrcContent(configDir, home string) string {
	dir := configDir
	if rel, err := filepath.Rel(home, configDir); err == nil && !strings.HasPrefix(rel, "..") {
		dir = "$HOME/" + filepath.ToSlash(rel)
	}
	return compartment.EnvrcMarker + "\n" +
		"export CLAUDE_CONFIG_DIR=\"" + dir + "\"\n" +
		"# Per-compartment identity and tokens (git author, SSH key, gh or glab config), if any.\n" +
		"if [[ -f \"" + dir + "/compartment.env\" ]]; then\n" +
		"  source \"" + dir + "/compartment.env\"\n" +
		"fi\n"
}

func allowInDirenv(codeRoot string) error {
	direnv, err := exec.LookPath("direnv")
	if err != nil {
		return nil
	}
	if out, err := exec.Command(direnv, "allow", codeRoot).CombinedOutput(); err != nil {
		return fmt.Errorf("direnv allow %s: %w: %s", codeRoot, err, strings.TrimSpace(string(out)))
	}
	return nil
}
