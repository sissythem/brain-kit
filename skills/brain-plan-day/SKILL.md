---
name: brain-plan-day
description: Start-of-day reset for the active compartment: roll unfinished actions over and pick today's few actions from the week's goals. Use when the user says "plan my day", "what's on today", "start of day" or opens the first session of the day asking what to work on.
---

# brain-plan-day

1. Run `brain path` on its own (not inside a compound command). Read
   `<vault>/00-home/top-of-mind.md` and `<vault>/00-home/backlog.md`.
2. Read the session notes written since the last working day (the most recent weekday before
   today; `<vault>/sessions/`, newest first) for each one's "State and next step".
3. **First run or empty vault**: when there are no session notes and no week goals, skip the
   review. Ask the user for this week's two or three goals (or run `brain-plan-week`), then go
   to step 5.
4. Otherwise show the user, briefly:
   - Today items still open from before, each with its last known state;
   - this week's goals and which have had no work yet;
   - backlog items that have become urgent or are now unblocked.
5. Agree today's actions with the user: at most five, each small enough to finish today and
   tied to a week goal where possible. One action is a fine day. Ask rather than decide when
   priorities conflict.
6. Rewrite the Today section of `top-of-mind.md` with the agreed list, one line per action:
   `- [ ] <action> (goal: <week goal>)`. Keep `[/]` on items still in progress. Leave the This-week section to `brain-plan-week`,
   unless step 3 applied.
7. Move items finished (`[x]`) or dropped (`[-]`) since the last plan into `<vault>/diary/YYYY/YYYY-MM-DD.md` (the day they
   finished), creating the file only when there is something to record:

   ```markdown
   # YYYY-MM-DD

   ## Shipped
   - <outcome> — <link>
   ```

   Drop nothing silently.
8. Offer to dispatch workers for the actions that can run in parallel (`brain-dispatch`).

Do not commit the vault: the session-end hook commits it. Keep `top-of-mind.md`
short: it is read at the start of every session.
