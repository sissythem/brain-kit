# Brain: acme

Vault: ~/brains/acme/vault
Session id: s-1

The conversation was compacted. Continue from the session note below and the vault, not
from what you remember, and keep updating that note.

## This session's note (2026-12-04-invoice-retry.md)

---
date: 2026-12-04
session_id: s-1
project: billing
---

# Retry backoff drafted, tests failing on the clock stub

## State and next step
- Two tests fail because the exporter reads the real clock. Next: inject the clock.

## Top of mind

# Top of mind

## Today

- [/] Add retry backoff to the invoice exporter (goal: exports stop failing at month end)
- [ ] Review the ledger schema change

## This week

- Exports stop failing at month end

## Brain rules

- Search this brain with `brain search "<query>"` (add `--project <slug>` to narrow it) before
  asking the user for context it may hold.
- Keep the Today list in 00-home/top-of-mind.md current without being asked: `[ ]` to do,
  `[/]` in progress, `[x]` done, `[-]` dropped. Mark an item `[/]` when work on it starts
  and `[x]` when it is finished, add work that is not listed as `[/]`, and say in one line
  what you changed.
- Write every pull request, merge request or issue as a link to its full URL.
- Write the session down as you go, not only at the end: once there is something worth keeping,
  create this session's note with the `brain-persist` skill, and update the same note after
  each finished piece of work, decision or change of plan. A fresh session, a `/clear` or a
  compaction then loses nothing. When the conversation grows long, update the note and suggest
  `/clear` to the user rather than letting it compact.
- Lead every report with the most important point (a failure or a loss before the successes).
- Before the session ends, or when asked to wrap up, use the `brain-persist` skill.
- Never write notes for this work outside ~/brains/acme/vault.

## Where content from this compartment may go

'acme' holds an employer's work.
- Never into a project compartment, and never take anything from one: a side project and an
  employer's work stay apart in both directions.
- Into a personal compartment only when the user asks, and only rewritten for the outside:
  no internal figures, customer or colleague names, internal tool or repository names, or
  unreleased plans. Mark what is written there with `source: acme (sanitised)`.
