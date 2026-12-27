# Setup

How to run brain-kit day to day once the [quick start](../README.md#quick-start) works: where
things live, how a session finds its compartment, and how to change a compartment later. The
examples use invented compartments: `acme` (work), `sidequest` (project) and `home` (personal).

## Where things live

| Path | What |
|---|---|
| `brain` on your `PATH` | the engine; the skills and the vault template are built into it |
| `~/.local/share/brain-kit/<version>/` | the skills and template a `brain` binary writes out (under `$XDG_DATA_HOME` when set), which each compartment's skill links point to |
| `~/.claude-<name>/brain.toml` | the manifest: name, vault, kind, code folders, tmux prefix, sync mode, default-profile setting, credentials to revoke at retirement |
| `~/.claude-<name>/compartment.env` | optional: environment variables for this compartment only |
| `~/.claude-<name>/skills/` | links to the engine's skills for this compartment's kind |
| `~/.claude-<name>/workers/<slug>.env` | the machine-local record of each worker session |
| `~/brains/<name>/vault` | the vault (see below) |
| `<code folder>/.envrc` | written by `brain new`: selects the profile and loads `compartment.env` |

A vault holds:

- `00-home/`: `top-of-mind.md` (today and this week), `backlog.md`, `projects.md`, and the
  settings files some skills write on their first run (`meetings.md`, `slack.md`, `standup.md`)
- `sessions/YYYY/MM/`: one note per session
- `knowledge/`: facts a later session would otherwise rediscover, indexed in `knowledge/README.md`
- `workers/`: one brief per worker session
- `meetings/YYYY/MM/`: meeting notes and transcripts
- `diary/YYYY/`: what shipped each day
- `inbox/`: anything not filed yet, including what another compartment handed over
- `outbox/`: drafts waiting for the user: material for another compartment, or something to post
  or send on the user's behalf (the `brain-handoff` skill)

The session start lists what waits in `inbox/` and `outbox/`.

The manifest is TOML, with a comment above each setting. `brain new` sets the kind, the default
profile and the code folders; edit the other settings by hand. brain-kit reads it without running
anything, and refuses a setting or value it does not know, naming it, rather than guessing.

## Starting Claude in the right compartment

- **In a terminal inside a code folder**, `claude` picks the profile through direnv.
- **Anywhere else**, use `brain run <name>`. A shell alias saves typing:
  `alias ca='brain run acme'`.
- **The desktop app and IDE extensions** do not read `.envrc`, so they run with the default
  `~/.claude`, which is not a compartment. Run `brain guard` once per machine to give `~/.claude`
  the brain hooks. A session of the default profile that starts in a compartment's folder then
  depends on how the compartment was created:
  - `--default-profile load`: the compartment's brain is loaded as if its own profile were in
    use. The session keeps the default profile's login, plugins and memory, so choose `load`
    only where those do not matter for the separation, typically a personal compartment;
  - `--default-profile warn` (the default): nothing is loaded, and the session is told to say it
    has the wrong profile and to leave the vault alone.

When the folders of two compartments are nested, the deepest one wins: one compartment can claim the
home folder and another a folder inside it.

## Keeping identities apart

Put what differs per compartment in `~/.claude-<name>/compartment.env`. The `.envrc`,
`brain run` and worker sessions all load it. For example:

```sh
export GIT_AUTHOR_EMAIL=you@acme.example GIT_COMMITTER_EMAIL=you@acme.example
export GIT_SSH_COMMAND="ssh -i ~/.ssh/id_acme -o IdentitiesOnly=yes"
export GH_CONFIG_DIR="$HOME/.config/gh-acme"
export GLAB_CONFIG_DIR="$HOME/.config/glab-acme"
```

Log each compartment into Claude with the account that should own its data, e.g. a work account
for `acme` and a personal one for `sidequest` and `home` (the README's
[limitations](../README.md#limitations) say why).

## More than one machine

1. Install the [requirements](../README.md#requirements) and `brain` itself, as in the
   [quick start](../README.md#quick-start).
2. Clone each vault to `~/brains/<name>/vault`.
3. Run `brain new <name> --kind <kind> --code-root <dir>` for each compartment. With an existing
   vault, it only adds the files the vault is missing.
4. Log each profile in and install its plugins.
5. Run `brain guard` if you use the desktop app.

Vaults move between machines through their git remotes: the start hook pulls, the end hook
pushes. Neither fails the session when offline; they say so and retry next time.

A code folder that appears under more than one path (a drive mounted in different places, say)
can be given to `brain new` once per path with `--code-root`. A vault on a drive that is not
mounted makes the start hook report it and load nothing.

## Workers

`brain-dispatch` writes a brief in `<vault>/workers/<slug>.md` and runs `brain worker start`,
which starts Claude through `brain run` in a detached tmux session named
`<tmux prefix><slug>`. The brief's `status:` moves `dispatched → working → blocked | done`, and
`brain-collect` sets `collected` or `parked`. A code worker ends at `blocked` with
`blocker: awaiting review of <link>`, since a person reviews and merges.

`brain worker list` shows each worker's session state (`working`, `waiting`, `needs-trust`,
`gone`) next to its brief's status. After a reboot, `brain worker revive --dry-run` shows which
unfinished workers would be resumed in their own conversations.

## Skills that need settings

Three work skills keep their settings in the vault, not here, so the engine holds nothing about
any employer. The Slack and standup skills ask on their first run and write the file; the
meetings skill uses defaults and offers to write it once a sync works:

- `brain-check-slack`: `00-home/slack.md`, with the channels to read and when Slack was last
  checked
- `brain-standup`: `00-home/standup.md`, with where the standup page lives and its layout
- `brain-sync-meetings`: `00-home/meetings.md`, with the calendar, the notes folders and the
  meetings to skip (without it: Claude's meeting notes, then Google Meet's Gemini notes, then
  Krisp, whichever connectors the profile has)

## Common changes

| Change | Do this |
|---|---|
| New compartment | `brain new <name> --kind work\|project\|personal --code-root <dir>`, then log in and install its plugins. Two compartments with the same first letter need `--tmux-prefix` for the second, since worker sessions are found by prefix |
| Change a compartment's kind | `brain new <name> --kind <kind>`; the skills are relinked |
| Add a code folder | `brain new <name> --code-root <dir>`; existing folders are kept |
| Change the sync mode | set `sync = "push"`, `"pr"` or `"automerge"` in `brain.toml`, after upgrading `brain` to a version that knows it |
| List credentials to revoke at retirement | `credentials = [...]` in `brain.toml` (tokens, SSH keys, cloud profiles) |
| Make a skill kind-specific | add `applies_to: <kind>[, <kind>]` to its frontmatter, then re-run `brain new <name>` for each compartment |
| Pick up a brain-kit update | upgrade `brain` (install the new release's package or archive, or run `go install` again), then re-run `brain new <name>` for each compartment and `brain guard` if you use it: they point the skill links at the new version's skills and refresh the hooks |
| Change the flow rules | `internal/flow/rules/<kind>.md`, the README, and the golden files (`go test ./cmd/brain -run Golden -update`) |
| Add a project inside a compartment | a row in `<vault>/00-home/projects.md`; `brain-persist` and `brain-dispatch` add rows themselves |
| Retire a compartment | `brain retire <name>` prints the plan, `--yes` deletes it; then revoke the credentials it lists by hand |

A manifest without a `kind` (e.g. edited by hand) gets only the shared skills and the strictest
flow rule (nothing leaves it) until `brain new <name> --kind <kind>` sets one.

## Health check

```sh
brain list                          # every compartment with its kind
brain worker list                   # inside a compartment: workers, session state, brief status
```
