---
name: brain-persist
description: Write this session back to the active compartment's brain vault: a session note, an updated top-of-mind, reusable knowledge and backlog items. Use as the work goes (once there is something worth keeping, then after each finished piece of work, decision or change of plan), before a session ends, before a /clear, and when the user says "wrap up", "persist", "save this to the brain" or "collect".
---

# brain-persist

The write-back is what makes the brain useful: tomorrow's session starts from what this one leaves.

Write it as you go, not only at the end. Anything that lives only in the conversation is lost
when the session ends, is cleared or is compacted; anything in the vault is not. Keep the
session note good enough that a fresh session could carry on from it alone, so the user can
`/clear` a long conversation instead of letting it compact (the start hook prints the note again
after either). Run this skill once there is something worth keeping, then again after each
finished piece of work, decision or change of plan; each run updates the same note.

Ask once before the session's first write when the brain rules say to ask before noting, and also
when this session was never shown any brain rules: it started outside the compartment, so you do
not know what they say. A request from the user to write counts as the answer, and a worker session
does not ask. After a no, do not run this skill again in that session, and leave the vault alone.

## 1. Find the vault

Run `brain path` on its own (not inside a compound command). If it fails, no compartment is
active: stop and tell the user. Never write session notes anywhere else, and never into
another compartment's vault.

**A worker session** (one started from a brief in `<vault>/workers/`) writes only steps 2, 4, 5
and 7, and updates its own brief's Status section: top-of-mind and the diary belong to the main
session, which updates them through `brain-collect`.

## 2. Write the session note

Resolve `project:` in `<vault>/00-home/projects.md` (slug, then alias, then slug prefix); when
nothing fits, add a row and tell the user in one line.

If a note under `<vault>/sessions/` (any year or month folder) already has this session's `session_id:`, update that note in
place. Otherwise create `<vault>/sessions/YYYY/MM/YYYY-MM-DD-<short-slug>.md` (append `-2`, `-3` if the
name is taken); when this session continues one that was cleared, link that note under State.

```markdown
---
date: YYYY-MM-DD
session_id: <from the session-start context, or unknown>
project: <slug from 00-home/projects.md>
---

# <One-line outcome>

## State and next step
- Where the work stands and the exact next action: what a fresh session needs first. Lead with
  what failed or is blocked.

## What was done
- Outcomes, with links: pull or merge requests, issues, files, commits.

## Decisions
- The decision and why. Name the source (call, message, document) so a later session can go back to it.

## Friction
- What went wrong or took a second explanation: a wrong assumption, a tool quirk, missing context.
```

Write what a colleague would need to continue, not a transcript, most important first. Leave a section out when it is
empty. Record all friction here, including friction with the setup itself: `brain-dream` reads
this section. Never include secrets, tokens or passwords.

## 3. Update top of mind

Edit `<vault>/00-home/top-of-mind.md`: mark finished Today items `[x]` (add the link) and
dropped ones `[-]`. For an item still in progress (`[/]`) or blocked, add one indented line
under it with its state and next step. Add a new next step only if it belongs to today or this week. Keep the file short; it is
read at every session start.

## 4. Capture reusable knowledge

A fact about this compartment's work that a later session would otherwise rediscover (how a
system behaves, a rule a person stated, a constraint) goes in `<vault>/knowledge/<topic>.md`.
Update an existing note in preference to adding a new one; search first with
`brain search "<topic>"`. Give it `project:` frontmatter like a session note. A new note gets a
line in `<vault>/knowledge/README.md` (create it when missing) saying when to read it, so a
fresh session can find what it needs without reading everything. When a fact is replaced,
correct or remove the old statement and record the outcome ("dropped, because ..."): stale
notes mislead agents more than missing ones.

Material that came from another compartment follows the flow rules in the session-start
context. In particular, anything taken from a work compartment into a personal one is
rewritten for the outside and marked `source: <compartment> (sanitised)`. Material arrives and
leaves through `inbox/` and `outbox/`, never by writing straight into another vault: the
`brain-handoff` skill stages, audits and files it.

## 5. Backlog

Follow-up work noticed but not done goes in `<vault>/00-home/backlog.md`, one line each with
enough context to act on. Do not start it.

## 6. Lessons about the setup itself

A lesson that is not about this compartment's work (a machine quirk, a better way of working
with agents, a flaw in a brain skill) needs a change outside the vault, because it must
survive the compartment being retired. Besides the Friction entry, propose the change to
brain-kit (its skills or code) or to `$CLAUDE_CONFIG_DIR/CLAUDE.md` to the user. When the user is not there to
answer, add it to the backlog as a line starting `setup:` so `brain-dream` picks it up.

## 7. Confirm

Run `brain reindex` (no output means it worked). Mid-session, stop here with one line to the user. Do not commit the vault: the session-end hook
commits and pushes it, or opens a pull request for it when the compartment syncs with `pr`. Tell the user in two or three lines what was written and where.
