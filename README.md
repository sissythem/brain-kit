<div align="center">

# brain-kit

**Long-term memory for Claude Code, kept in separate compartments.**

One compartment for an employer's work, one for a side project, one for the rest of your life:<br/>
each with its own Claude profile, its own notes vault in git, and rules about what may move to the others.

[![test](https://github.com/sissythem/brain-kit/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/sissythem/brain-kit/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/sissythem/brain-kit)](https://github.com/sissythem/brain-kit/releases)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue.svg)](LICENSE)
[![Go 1.26+](https://img.shields.io/github/go-mod/go-version/sissythem/brain-kit?label=go)](go.mod)
[![golangci-lint](https://img.shields.io/badge/lint-golangci--lint-00ADD8?logo=go)](https://golangci-lint.run/)
[![GoReleaser](https://img.shields.io/badge/release-GoReleaser-00ADD8)](https://goreleaser.com/)
[![Conventional Commits](https://img.shields.io/badge/Conventional%20Commits-1.0.0-yellow.svg)](https://www.conventionalcommits.org)

</div>

---

## Why

Claude Code starts every session with no memory of the last one. A vault of markdown notes fixes
that: the session reads the latest state when it starts and writes back what it learned as it
works. The next session, or a fresh one after `/clear`, carries on from the notes.

However, one vault for everything means a session on a side project can read notes about an
employer's customers, and a session at work can pick up a side project's ideas. Tags or folders
inside one vault do not stop that: one missed tag, or one direct read, shows a session
everything. brain-kit therefore keeps the compartments physically apart:

- **Separate everything.** Each compartment has its own config directory, git repository and
  search index, so a session in one has nothing of the others loaded.
- **Picked by folder.** `direnv` chooses the compartment from the folder you start Claude in.
- **Told the rules.** Every session learns at start which way content may move, and moves it only
  when you ask.

brain-kit is the engine: a `brain` command, Claude Code hooks and a set of skills. It never holds
notes. Notes live in each compartment's vault.

```mermaid
flowchart LR
  subgraph engine[brain-kit]
    B[brain CLI<br/>hooks + skills]
  end
  subgraph W[work: acme]
    WC[~/.claude-acme] --- WV[(acme vault)]
  end
  subgraph P[project: side]
    PC[~/.claude-side] --- PV[(side vault)]
  end
  subgraph H[personal: me]
    HC[~/.claude-me] --- HV[(me vault)]
  end
  B --> W & P & H
  W -- sanitised, on request --> H
  P -- on request --> H
  H -- named item only --> W & P
  W x--x P
```

## How it works

### 1. A compartment is a profile plus a vault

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

### 2. A session reads, writes as it goes, and syncs at the end

- **Start.** The hook pulls the vault and prints the compartment's top of mind, the latest
  session note, notes related to the current folder, the brain rules and the flow rules below.
- **During.** The `brain-persist` skill keeps one session note current after each piece of work,
  so the conversation can be cleared at any time. After `/clear` the start hook prints the
  previous session's note in full; after a compaction, the current session's own note.
- **End.** The hook commits the files this session changed, pushes them and refreshes the search
  index. With `sync = "pr"` in `brain.toml` it opens one pull request per session instead, for
  vaults you want to review before they change, and leaves the working tree as it was. With
  `sync = "automerge"` it merges that pull request at once and pulls, so the vault is left clean.
- **Several sessions at once.** A tool hook claims each vault file a session writes, with a file
  tool or a shell command, so each session's end commits only its own files and never sweeps up
  another's unfinished work. A file two sessions both changed goes with whichever ends first.
  Changes nobody claimed, such as edits made in another editor, are committed by a session that
  ends while no other session is live.

### 3. Flow rules decide where content may go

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

Material leaves a compartment through its `outbox/` and arrives in another's `inbox/`. The
`brain-handoff` skill stages each item as a draft, audits it against a checklist, and lets it go
only on your word.

## What a session sees

The start of a session in a work compartment called `acme`, shortened (the content is invented;
the [golden files](cmd/brain/testdata/golden/) hold the full output for ten vaults):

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

## Quick start

You need Linux or macOS, Claude Code, `git`, `tmux`, and `direnv` with its shell hook. `gh` is
optional, for `sync = "pr"` and `"automerge"`, and [qmd](https://www.npmjs.com/package/@tobilu/qmd) is optional for
better search (without it, search falls back to `grep`).

1. Download `brain` from the [Releases page](https://github.com/sissythem/brain-kit/releases).
   The packages put `brain` in `/usr/bin` and install `git` and `tmux` with it. With the amd64
   files shown (use the `arm64` ones on ARM and Apple silicon):

   ```sh
   # Fedora
   sudo dnf install ./brain-kit_0.2.0_linux_amd64.rpm

   # Arch Linux and EndeavourOS
   sudo pacman -U ./brain-kit_0.2.0_linux_amd64.pkg.tar.zst

   # macOS and other Linux: unpack the archive and put brain on your PATH
   tar -xzf brain-kit_0.2.0_darwin_amd64.tar.gz brain
   mkdir -p ~/.local/bin && mv brain ~/.local/bin/
   ```

   The binary is not signed, so macOS refuses to run it if a browser downloaded the archive.
   Clear the quarantine flag: `xattr -d com.apple.quarantine ~/.local/bin/brain`. To check a
   download, put it next to the release's `checksums.txt` and run
   `sha256sum --ignore-missing -c checksums.txt` (`shasum -a 256` on older macOS).

2. Create a compartment and log its profile in:

   ```sh
   brain new acme --kind work --code-root ~/code/acme
   brain run acme                                    # log in and install plugins for this profile
   ```

3. Start `claude` in `~/code/acme`: it loads the `acme` compartment. Add a compartment per part
   of your life, each logged in with the account that should own its data.

[Setup](docs/setup.md) covers the rest: more machines, the desktop app, keeping git and GitHub
identities apart, and changing a compartment.

### Other ways to get it

- **Build from source** with Go 1.26 or later: `go install github.com/sissythem/brain-kit/cmd/brain@latest`.
- **The desktop app** reads no `.envrc`: `brain guard` installs hooks in `~/.claude` that load or
  warn by folder. See [setup](docs/setup.md#starting-claude-in-the-right-compartment).

## Commands

```sh
brain new <name> --kind work|project|personal --code-root <dir> [--sync push|pr|automerge]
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

The separation is a convention every session is told, not a wall the operating system enforces:

- **Separation relies on each session following its rules.** A session can read any file your
  user can. A separate operating-system user per compartment, or a separate machine for work,
  would let file permissions enforce it.
- **One Claude login shares connectors.** Compartments logged in with the same account share its
  claude.ai connectors (Slack, Drive, Gmail and others) and its data retention. Log in each
  compartment with the account that should own its data.
- **The guard only warns.** A session started outside its compartment's profile is told so, but
  its profile cannot be changed while it runs.

The reasoning behind the design is in the
[compartment model design record](specs/2026-11-23-compartment-model-design.md).

## Architecture

A single Go binary with the skills, hook text and vault template embedded, so one download is the
whole engine:

```
cmd/brain/          the CLI: new | list | run | guard | path | search | worker | retire | hook | version
internal/
  compartment/      brain.toml manifest, finding the active compartment, Claude settings
  flow/             flow rules per kind, printed at session start
  frontmatter/      note frontmatter parsing
  hook/             session start and end, vault-file claims, and a waiting mark on tmux
  provision/        brain new: .envrc, guard hooks, CLAUDE.md, settings, skill links
  retire/           planning and carrying out the removal of a compartment
  search/           qmd search with a grep fallback
  vault/            notes, git sync (push or pull request), outbox and inbox
  worker/           tmux worker sessions: start, record, revive
skills/             one folder per skill, linked into compartments by kind
templates/          the vault skeleton and the CLAUDE.md block brain new writes
```

- **Fail closed.** Without a `brain.toml` nothing loads and nothing is written, so a wrong profile
  costs context, never a leak.
- **Real tools in tests.** End-to-end scripts drive the real binary with real `git` and `tmux`,
  against a throwaway home folder.
- **Strict tooling.** `go vet`, the race detector and golangci-lint (with `gofmt`) run in CI on
  Linux and macOS, and Dependabot keeps dependencies and actions current.

## Development

Needs Go 1.26 or later, `git` and `tmux`.

```sh
go test ./...
```

The unit tests sit next to the code. The end-to-end tests in `cmd/brain/testdata/script/` run
the real `brain` binary against a throwaway home folder, with stand-ins for `claude` and `gh` and
a tmux server of their own, so they touch nothing of yours.

What the session-start hook prints is the context every session starts from, so a test compares
it, for ten invented vaults, with the files in `cmd/brain/testdata/golden/` byte for byte. When you
change that output on purpose, rewrite the files and review the diff:

```sh
go test ./cmd/brain -run Golden -update
```

To try a change to a skill without rebuilding, point `BRAIN_KIT_ROOT` at your checkout: `brain
new` then links the checkout's `skills/` instead of the copy built into the binary.

[Releasing](docs/releasing.md) covers tagging a version and what each release contains.

## Licence

[MIT](LICENSE)
