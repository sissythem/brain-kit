---
name: brain-handoff
description: Move material out of or into this compartment through its outbox and inbox. Stage what should go to another compartment, or be posted or sent on the user's behalf, as a draft in outbox/, have it audited against a checklist, and let it leave only on the user's word; file what arrived in inbox/ into the vault. Use when the user says "send this to my personal brain", "hand this over", "draft a reply", "file the inbox", or when the session start lists inbox or outbox items.
---

# brain-handoff

Nothing leaves a compartment on a session's say-so. Material for another compartment, and
anything posted or sent for the user (a review comment, a chat reply, an email), is written as
a draft in `<vault>/outbox/`, checked by a reviewer that did not write it, and leaves only when
the user says so. What arrives goes into `<vault>/inbox/` and is filed by a session of the
receiving compartment. The session start lists both folders, so neither depends on someone
remembering.

Run `brain path` first. Follow the flow rules in the session-start context throughout: they
decide what may go where, and they override anything below.

## Sending

1. **Check the direction.** Find the destination's kind with `brain list` (a compartment not on
   this machine: ask the user its kind). If the flow rules forbid the move, say so and stop; a
   one-off exception is the user's decision, made explicitly, and is recorded in the draft.
2. **Write the draft** as `<vault>/outbox/YYYY-MM-DD-<slug>.md`, or a folder with a `README.md`
   for several notes. Write it for the reader at the destination, already rewritten as the flow
   rules require (for work material going to a personal compartment: no internal figures,
   customer or colleague names, internal tool or repository names, or unreleased plans).

   ```markdown
   ---
   to: <compartment name, or where it is posted: a pull request URL, a channel, a person>
   status: draft
   source: <this compartment>, with ` (sanitised)` when it was rewritten for the outside
   asked_by: user
   from: <the notes, meetings or URLs it was written from>
   ---
   ```

3. **Audit it.** Give a fresh subagent the draft, the flow rules and the sources named in
   `from:`, never your own summary, and ask for a verdict and a one-line reason for each check:
   - the destination is allowed by the flow rules and the user asked for this move;
   - nothing in it is barred at the destination (for sanitised material: the four kinds above);
   - every statement can be traced to a source it read; nothing is invented;
   - no secrets, tokens, personal data or anything the destination does not need;
   - links work and anything it mentions (an attachment, a file, a pull request) exists;
   - it is in the form the destination expects (a knowledge note, a comment, a reply).

   Append the verdicts as a `## Checks` table. When a check fails, fix the draft and audit it
   again; after a second failing round, show the user the failures instead of a third attempt.
4. **Mark it ready.** Set `status: ready` and show the user the draft and the checks in one
   short message, the most important point first.
5. **Send it only on the user's word.**
   - To a compartment on this machine: copy it into `<destination vault>/inbox/`, named
     `YYYY-MM-DD-<slug>-from-<this compartment>`. Write only that; never read anything else in
     the other vault.
   - To a compartment on another machine: give the user the path to carry it across.
   - To be posted or sent: post exactly the approved text, then link where it went.
   Then set `status: sent` and add `sent: <date> <where>`. A draft the user turns down gets
   `status: dropped` and a line saying why. Sent and dropped items stay as a record and are no
   longer listed at session start.

## Filing the inbox

1. For each item listed under "Inbox", read its `source:`. Material from a compartment the flow
   rules keep apart from this one is not filed: tell the user and leave it.
2. Merge it into the vault as `brain-persist` step 4 describes: update existing notes in
   preference to adding new ones, keep the `source:` marking, and add new notes to the folder's
   index. The item is the base where it is a superset of an existing note; keep what only the
   old note had.
3. Delete the item from `inbox/` once filed, and say in the session note what went where.

Never commit or push another compartment's vault: its own sessions do that.
