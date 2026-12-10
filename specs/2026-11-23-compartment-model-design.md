# Compartment model: kinds, flow rules and closing the bypasses

Date: 2026-11-23. The design record behind compartment kinds, the flow rules, and the guards for
sessions that start without their compartment's profile. The README describes how the result
is used; this page says why it is built this way.

## Goal

Three parts of one person's life stay apart: an employer's work, a side project, and everything
else (career, writing, learning, home). A session working on one sees nothing of the others.
Content moves between them only in the directions the user allows. A session that starts
without the right profile notices it, instead of writing in the wrong place.

## Why compartments, and not one vault with scopes

The simpler design is one vault whose notes carry an area and a project in their frontmatter,
with private notes in a subtree that has its own search index. That gives clean separation by
default, but no access control: one missed tag or one direct read shows a session everything.
It suits a person whose work and side projects may all be visible to every session.

Here the three parts have different owners and different risks (an employer's confidential
work, a side project's intellectual property, private life). Therefore each compartment has its
own Claude config directory (login, plugins, memory), vault and git remote, search index, tmux
prefix for its workers, and optionally its own git and GitHub identity. The README's
[How it works](../README.md#how-it-works) lists where each lives.

The design also needs:

- a project registry in `00-home/projects.md`, to narrow search to one project inside a
  compartment;
- a status in each worker's brief (`dispatched` to `collected`), so `brain-status` and
  `brain-revive-workers` can tell finished workers from unfinished ones;
- marks on Today items (`[ ]`, `[/]`, `[x]`, `[-]`) and full URLs for every link, so the next
  session can read the state without asking;
- a test that plants marker text in one compartment and checks it never reaches another's
  context or search.

Left out on purpose: a private subtree (a personal compartment already is one), a second agent
harness, remote worker hosts and a dashboard.

## Kinds

Every manifest has a `kind`:

| Kind | Holds | Example |
|---|---|---|
| `work` | an employer's work | `acme` |
| `project` | a side project, possibly a business of its own | `sidequest` |
| `personal` | the person's own life and career | `home` |

`brain new` refuses a new compartment without a kind. A manifest without one fails closed; the
[setup guide](../docs/setup.md#common-changes) says what it gets and how to set one.

### Skills by kind

A skill's `applies_to:` frontmatter lists the kinds it is for; without it, the skill is for all.
`brain new` links the matching skills and removes links to the others, so changing a kind is
one command.

| Skill | Kinds | Why |
|---|---|---|
| `brain-standup`, `brain-check-slack` | work | standups and a team Slack belong to an employer |
| `brain-sync-meetings` | work, project | the calls worth keeping verbatim are with colleagues and customers |
| `brain-pm-tech-lead` | project, personal | unattended coordinators suit low-risk work, not an employer's repositories |
| everything else | all | |

## Flow rules

The rules themselves are in the [README](../README.md#flow-rules). The reasoning:

- **Work and project never meet**, in either direction, so an employer's intellectual property
  and a side project's stay unmixed.
- **Work reaches personal only rewritten for the outside**, because the personal compartment is
  where career material (a CV, an article) is written, and those are read by anyone.
- **Material reaches the personal compartment through the user**, never by a session reading
  another compartment's vault. The user is the only path between compartments, so every move is
  a decision someone made.
- **Moves go through an outbox and an inbox.** A session stages what should leave as a draft in
  its own `outbox/`, a reviewer that did not write it checks the draft against the flow rules and
  a checklist (allowed destination, nothing barred, every statement traceable to a source), and
  it leaves only on the user's word, into the destination's `inbox/`. Agents running in
  production are guarded the same way: drafts and a checklist at the exit rather than a direct
  "send". The session start lists both folders, so a hand-over is not lost when nobody remembers
  it.
- **The rules are printed at every session start** by the session-start hook, worded for the
  compartment's kind, rather than written into each profile's `CLAUDE.md`. An update to
  brain-kit then rewords them for every compartment at once, and editing a profile's
  `CLAUDE.md` does not change them.

## Ownership and hosting

Each vault's remote is chosen by its owner, compartment by compartment. Separation here is about
keeping contexts apart; who owns the notes and where they may be stored is set by whoever owns
the material (for work notes, usually the employer's policy), and brain-kit does not decide it.

## Closing the bypasses

`CLAUDE_CONFIG_DIR` chooses the compartment, and direnv sets it from each code folder's
`.envrc`. Anything that does not read `.envrc` (the desktop app, IDE extensions, a terminal
opened elsewhere) runs with the default `~/.claude`. That has no manifest, so the brain hooks
print nothing and the session works without its brain or rules. Three pieces close the gap:

1. **`brain run <name> [args]`** starts Claude with the compartment's config directory and
   `compartment.env`. Workers start through it as well.
2. **`brain guard [config dir]`** gives a profile that is not a compartment (`~/.claude` by
   default) the brain hooks and the skills meant for every kind. A session of that profile that
   starts in a compartment's folder either loads that compartment's brain (`load`) or is told it
   has the wrong profile (`warn`, the default); [setup](../docs/setup.md#starting-claude-in-the-right-compartment)
   describes both. `warn` is the default because a `load` session keeps the default profile's
   login, plugins and memory, which is only acceptable where those do not matter for the
   separation.
3. **`compartment.env`** keeps identities apart: a different git author and SSH key, and
   separate `gh` and `glab` configurations per compartment, loaded by `.envrc`, `brain run` and
   workers.

## Known limitations

The README's [limitations](../README.md#limitations) list them. The design accepts them because
each fix (separate accounts, separate operating-system users) sits outside brain-kit and can be
added without changing it.

## Tests

The end-to-end tests in `cmd/brain/testdata/script/` check that kinds decide the linked skills
and can be changed; that the start hook states the flow rules; that a second compartment's
marker text never reaches the first one's context or search; that `--project` narrows search; that
the guard warns in code folders and vaults and is silent elsewhere; that `brain run` loads the
profile and env file; and that revive leaves finished workers closed.
