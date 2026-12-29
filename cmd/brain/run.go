package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/worker"
)

// compartmentEnvName is the optional file of shell exports for one compartment only (git author,
// SSH key, gh or glab config), next to its manifest.
const compartmentEnvName = "compartment.env"

// launchScript loads the compartment's env file, when it has one, and replaces itself with
// the agent (Claude Code or Lumo Code). compartment.env is the user's own shell file, so a shell has to read it.
const launchScript = `env_file="$1"; agent="$2"; shift 2; if [ -f "$env_file" ]; then . "$env_file"; fi; exec "$agent" "$@"`

// runRun starts the installed agent, Claude Code or else Lumo Code, with a compartment's profile, for launchers that do not read .envrc (the
// desktop app, IDE terminals, scripts, worker sessions). It replaces this process with the agent.
func runRun(_ context.Context, args []string, _, _ io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: brain run <name> [agent arguments]")
	}
	finder, err := finderFromEnvironment()
	if err != nil {
		return err
	}
	manifest, err := finder.ByName(args[0])
	if err != nil {
		return err
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		return err
	}
	agent, err := worker.FindAgent()
	if err != nil {
		return err
	}
	return syscall.Exec(bash, launchArgs(agent, manifest, args[1:]), launchEnv(manifest, os.Environ()))
}

// launchArgs is bash's argument list: the script, a name for $0, the env file, the agent, then
// the agent's arguments as given.
func launchArgs(agent worker.Agent, manifest compartment.Manifest, agentArgs []string) []string {
	envFile := filepath.Join(manifest.ConfigDir, compartmentEnvName)
	return append([]string{"bash", "-c", launchScript, "brain-run", envFile, string(agent)}, agentArgs...)
}

// launchEnv is the environment with CLAUDE_CONFIG_DIR set to the compartment's config directory,
// replacing any value it had.
func launchEnv(manifest compartment.Manifest, environ []string) []string {
	env := make([]string, 0, len(environ)+1)
	for _, entry := range environ {
		if strings.HasPrefix(entry, "CLAUDE_CONFIG_DIR=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "CLAUDE_CONFIG_DIR="+manifest.ConfigDir)
}
