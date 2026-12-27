package main

import (
	"fmt"
	"io"
)

// usage lists every command, for `brain`, `brain help`, `brain -h` and `brain --help`.
const usage = `Usage: brain <command>

  new <name> --kind work|project|personal [--config-dir D] [--vault V]
      [--code-root R]... [--tmux-prefix P] [--sync push|pr|automerge] [--default-profile load|warn]
                      create a compartment, or repair or change one (safe to re-run)
  list                show every compartment on this machine
  run <name> [args]   start Claude with a compartment's profile (where .envrc is not read)
  guard [config dir]  give a profile that is not a compartment (default ~/.claude, used by the
                      desktop app) the brain hooks: its sessions load the compartment whose folder
                      they start in, or are warned when that compartment keeps to its own profile
  path                print the active compartment's vault path
  search [--project <slug>] <query> [n]
                      search the active compartment's vault, optionally one project's notes
  reindex             refresh the active compartment's search index
  retire <name> [--yes]
                      show what retiring would delete; delete it with --yes
  worker start <slug> [--dir D] [--worktree]
                      launch a Claude session for the brief workers/<slug>.md
  worker list         workers and their state: working, waiting, needs-trust or gone
  worker peek <slug> [lines]
                      show what the worker's terminal shows, without attaching
  worker attach <slug> | send <slug> <message> | stop <slug>
  worker revive [--dry-run]
                      reopen unfinished workers whose tmux session ended (after a reboot)
  hook <name>         run one of the hooks settings.json calls (session-start, session-end,
                      bell-mark, bell-clear)
  version             print brain-kit's version
  help                print this list

The active compartment is the one whose manifest sits in $CLAUDE_CONFIG_DIR, or else the one whose
folder holds the current directory when it allows loading (--default-profile load).
`

// isHelp reports whether the arguments ask for the list of commands: none at all, or a help word.
func isHelp(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "help", "-h", "--help":
		return true
	}
	return false
}

func printUsage(stdout io.Writer) error {
	_, err := fmt.Fprint(stdout, usage)
	return err
}
