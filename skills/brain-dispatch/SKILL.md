---
name: brain-dispatch
description: Turn an action into a worker: write a brief in the vault and launch a separate agent session for it in tmux. Use when the user says "dispatch", "start a worker for X", "run these in parallel" or picks several Today actions to work on at once.
---

# brain-dispatch

One worker per task, each a separate agent session the user can attach to. Past about three
workers at once, suggest a manager (`brain-pm-tech-lead`) instead of more hand-driven ones.

## 1. Write the brief

Resolve the project in `<vault>/00-home/projects.md` (run `brain path` on its own for the vault):
the slug, then an alias, then a slug prefix. When nothing fits, add a row and tell the user in
one line. Pick a slug: `<project>-<task>` in lower case with dashes (`billing-retry-backoff`).
Write `<vault>/workers/<slug>.md`:

```markdown
---
date: YYYY-MM-DD
project: <project slug>
status: dispatched
---

# <Task in one line>

## Goal
What done looks like, as something that can be checked.

## Context
Pointers, not copies: note paths in this vault, the meeting or message a requirement came
from, the repository and files, the ticket. State each assumption this brief rests on.

## Constraints
What must not change; what needs the user's approval; how the work is delivered. The default
is one small pull or merge request that the agent never merges; write down anything different
the user asked for. On an ambiguity the brief does not settle, the worker picks the cheaper
reasonable option, records the assumption in Status and carries on; it waits for the user only
before something hard to undo or outward-facing.

## Status
(the worker keeps this current as it goes, most important first: what is blocked or failed,
then the assumptions it made, then progress, so the work survives a restart)
```

The worker moves `status:` through `dispatched → working → blocked | done`; `brain-collect`
sets `collected`, or `parked` when the user puts the work aside. A code worker ends at
`blocked` with `blocker: awaiting review of <link>`, because only a person merges; `done` is
for work with nothing left to merge.

A brief is good when a colleague with no context could start from it. Search the vault first
(`brain search`) so the worker starts with what is already known.

## 2. Launch

```sh
brain worker start <slug> --dir <repository or working directory> [--worktree]
```

Use `--worktree` for code work in a repository where other work is going on. For work without
a repository, use a scratch directory, not the vault and not another project's checkout.

## 3. Check it started

Run `brain worker list` a few seconds later:

- `needs-trust`: Claude Code is asking whether the folder is trusted. Only the user may answer:
  tell them to run `brain worker attach <slug>`. Never answer it for them.
- `working`, then `waiting`: the worker has checked its brief and proposed a plan. Read it with
  `brain worker peek <slug>` and show the user; the worker waits for their approval, sent with
  `brain worker send <slug> "<answer>"` or by attaching.

## 4. Record

Mark the action's Today line in `<vault>/00-home/top-of-mind.md` as `[/]` and append
` — worker: <slug>`. Tell the user the tmux session name and that `brain worker list` shows who
is waiting. Dispatch and collect are the only places a dispatched action's Today line changes:
the worker never edits top-of-mind.
