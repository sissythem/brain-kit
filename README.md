# brain-kit

Long-term memory for Claude Code, kept in separate compartments: one for an employer's work, one
for a side project, one for the rest of your life. Each compartment has its own Claude profile,
its own notes vault in git, and rules about what may move to the others.

brain-kit is the engine: a `brain` command, Claude Code hooks and a set of skills. It never holds
notes. Notes live in each compartment's vault.

## Why

Claude Code starts every session with no memory of the last one. A vault of markdown notes fixes
that: the session reads the latest state when it starts and writes back what it learned as it
works. The next session, or a fresh one after `/clear`, carries on from the notes.

However, one vault for everything means a session on a side project can read notes about an
employer's customers, and a session at work can pick up a side project's ideas. Tags or folders
inside one vault do not stop that: one missed tag, or one direct read, shows a session
everything. Therefore brain-kit keeps the compartments physically apart (separate config
directories, git repositories and search indexes) and tells every session, at start, which way
content may move.

## How it works

A **compartment** is one Claude config directory plus one vault:

| Piece | Default location | Shared between machines |
|---|---|---|
| Config directory: login, plugins, skills, `CLAUDE.md` and the `brain.toml` manifest | `~/.claude-<name>` | no |
| Vault: markdown notes in their own git repository | `~/brains/<name>/vault` | yes, through the vault's git remote |
| Engine: the `brain` binary, with the skills and vault template built in | on your `PATH` | installed on each machine |

A session picks its compartment through `CLAUDE_CONFIG_DIR`. `brain new` writes a `.envrc` in
each of the compartment's code folders, so `direnv` sets the variable when you `cd` into one.
A config directory without a `brain.toml` is not a compartment: the hooks load no notes and the
skills stop when `brain path` fails, so a mistake leaves a session without its notes rather than
writing them in the wrong place.

Over a session:

- **Start**: the hook pulls the vault and prints the compartment's top of mind, the latest
  session note, notes related to the current folder, the brain rules and the flow rules below.
- **During**: the `brain-persist` skill keeps one session note current after each piece of work,
  so the conversation can be cleared at any time. After `/clear` the start hook prints the
  previous session's note in full; after a compaction, the current session's own note.
- **End**: the hook commits the vault, pushes it and refreshes the search index. With
  `sync = "pr"` in `brain.toml` it opens one pull request per session instead, for vaults you
  want to review before they change.

### Flow rules

Each compartment has a **kind**, which decides the skills it gets and where its content may go.
Content moves only in these directions, and only when you ask for that item:

| From \ To | work | project | personal |
|---|---|---|---|
| **work** | | never | rewritten for the outside, marked `source: <name> (sanitised)` |
| **project** | never | | marked `source: <name>` |
| **personal** | only the item you name | only the item you name | |

"Rewritten for the outside" means what a public post or a CV could say: no internal figures,
customer or colleague names, internal tool or repository names, or unreleased plans. Work and
project never meet, so an employer's intellectual property and a side project's do not mix.

### What a session sees

The start of a session in a work compartment called `acme`, shortened (the content is invented):

```markdown
# Brain: acme

Vault: ~/brains/acme/vault
Session id: 7c41

## Top of mind

# Top of mind

## Today

- [/] Add retry backoff to the invoice exporter (goal: exports stop failing at month end)
- [ ] Review the ledger schema change

## Latest session note (2026-12-04-invoice-retry.md)

# Retry backoff drafted, tests failing on the clock stub

## State and next step
- Two tests fail because the exporter reads the real clock. Next: inject the clock.

## Brain rules
...

## Where content from this compartment may go

'acme' holds an employer's work.
- Never into a project compartment, and never take anything from one: a side project and an
  employer's work stay apart in both directions.
- Into a personal compartment only when the user asks, and only rewritten for the outside: ...
```

## Requirements

- Linux or macOS
- Claude Code, `git` and `tmux`
- `direnv` with its shell hook, so `claude` picks the right profile in each code folder
- Optional: `gh` for `sync = "pr"`, and [qmd](https://www.npmjs.com/package/@tobilu/qmd) for
  better search (without it, search falls back to `grep`)

## Quick start

Download `brain` from the [Releases page](https://github.com/sissythem/brain-kit/releases). Each
release has archives and packages for Fedora and Arch Linux (see [Releasing](#releasing)); the
packages put `brain` in `/usr/bin` and install `git` and `tmux` with it. For v0.1.0, with the
amd64 files shown (use the `arm64` ones on ARM and Apple silicon):

```sh
# Fedora
sudo dnf install ./brain-kit_0.1.0_linux_amd64.rpm

# Arch Linux and EndeavourOS
sudo pacman -U ./brain-kit_0.1.0_linux_amd64.pkg.tar.zst

# macOS and other Linux: unpack the archive and put brain on your PATH
tar -xzf brain-kit_0.1.0_darwin_amd64.tar.gz brain
mkdir -p ~/.local/bin && mv brain ~/.local/bin/
```

The binary is not signed, so macOS refuses to run it if a browser downloaded the archive. Clear
the quarantine flag the browser set: `xattr -d com.apple.quarantine ~/.local/bin/brain`.

Or build it with Go 1.25 or later:

```sh
go install github.com/sissythem/brain-kit/cmd/brain@latest
```

To check a download, put it next to the release's `checksums.txt` and run
`sha256sum --ignore-missing -c checksums.txt` (`shasum -a 256` in place of `sha256sum` on older
macOS).

Then create a compartment and log its profile in:

```sh
brain new acme --kind work --code-root ~/code/acme
brain run acme                                    # log in and install plugins for this profile
```

After that, `claude` in `~/code/acme` starts in the `acme` compartment. Add a compartment per
part of your life, each logged in with the account that should own its data.

[`docs/setup.md`](docs/setup.md) covers the rest: more machines, the desktop app, keeping git
and GitHub identities apart, and changing a compartment.

## Commands

```sh
brain new <name> --kind work|project|personal --code-root <dir> [--sync push|pr]
          [--default-profile load|warn] [--tmux-prefix <p>]
                                     # create or repair a compartment, or change its kind
brain list                           # every compartment on this machine
brain run <name> [claude args]       # start Claude in a compartment where .envrc is not read
brain guard [config dir]             # brain hooks for ~/.claude (the desktop app): load or warn by folder
brain path | search [--project <slug>] "<query>" [n] | reindex   # vault path; search it; rebuild the index
brain worker start|list|peek|attach|send|stop|revive [--dry-run]
brain retire <name> [--yes]          # prints the plan; deletes only with --yes
```

## Skills

| Skill | Use |
|---|---|
| `brain-persist`, `brain-orient`, `brain-status` | write the session down; load more history; a quick "where am I" |
| `brain-handoff` | move material between compartments, or post it for you, as an audited draft in `outbox/`; file what arrives in `inbox/` |
| `brain-plan-day`, `brain-plan-week` | pick today's few actions; review the week and set two or three goals |
| `brain-dispatch`, `brain-collect`, `brain-monitor`, `brain-revive-workers` | run one Claude session per task in tmux, check its work, bring it back after a reboot |
| `brain-pm-tech-lead` (project, personal) | a project manager and a tech lead session that coordinate workers, for work where a mistake is cheap |
| `brain-standup` (work) | the standup from the session notes, written to the team's standup page |
| `brain-check-slack` (work) | Slack since the last check: what needs you, and lasting facts into the vault |
| `brain-sync-meetings` (work, project) | meeting notes and transcripts into the vault, verbatim |
| `brain-dream` | turn friction that recurs across session notes into changes to the setup |

A skill with a kind in brackets is linked only into compartments of that kind.

## Limitations

- **Separation relies on each session following its rules.** A session can read any file your
  user can. A separate operating-system user per compartment, or a separate machine for work,
  would let file permissions enforce it.
- **One Claude login shares connectors.** Compartments logged in with the same account share its
  claude.ai connectors (Slack, Drive, Gmail and others) and its data retention. Log in each
  compartment with the account that should own its data.
- **The guard only warns.** A session started outside its compartment's profile is told so, but
  its profile cannot be changed while it runs.

The reasoning behind the design is in
[`specs/2026-11-23-compartment-model-design.md`](specs/2026-11-23-compartment-model-design.md).

## Tests

```sh
go test ./...
```

The unit tests sit next to the code. The end-to-end tests in `cmd/brain/testdata/script/` run
the real `brain` binary against a throwaway home folder, with stand-ins for `claude` and `gh` and
a tmux server of their own, so they touch nothing of yours; they need `git` and `tmux`.

What the session-start hook prints is the context every session starts from, so a test compares
it, for ten invented vaults, with the files in `cmd/brain/testdata/golden/` byte for byte. When you
change that output on purpose, rewrite the files and review the diff:

```sh
go test ./cmd/brain -run Golden -update
```

To try a change to a skill without rebuilding, point `BRAIN_KIT_ROOT` at your checkout: `brain
new` then links the checkout's `skills/` instead of the copy built into the binary.

## Releasing

To release, tag the commit on `main` and push the tag:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The tag runs [`release.yml`](.github/workflows/release.yml), which runs GoReleaser with
[`.goreleaser.yaml`](.goreleaser.yaml). It builds `brain` with the version from the tag (what
`brain version` prints) and attaches to a GitHub release:

- a `.tar.gz` for Linux and macOS, on amd64 and arm64, holding the binary, `LICENSE` and
  `README.md`
- an `.rpm` (Fedora) and a `.pkg.tar.zst` (Arch Linux) for Linux amd64 and arm64, which depend on
  `git` and `tmux` and recommend `direnv`
- `checksums.txt`, and a changelog of the `feat:` and `fix:` commits since the previous tag

Nothing is published anywhere else, so a release needs no setup beyond the workflow's own token.

Every pull request runs `goreleaser check` and a snapshot build in CI, checks that every archive
and package is there and in `checksums.txt`, and opens the amd64 `.rpm` and Arch package to check
their dependencies and files. `goreleaser release --snapshot --clean` builds the same files into
`dist/` locally and publishes nothing.

## Licence

[MIT](LICENSE)
