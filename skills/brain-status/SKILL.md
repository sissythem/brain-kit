---
name: brain-status
description: Quick, read-only "where am I" for the active compartment: today's actions, this week's goals and the workers grouped by what they need. Use when the user asks "where am I at", "status", "what's running" or "what's left today"; lighter than brain-orient.
---

# brain-status

Read only: this skill changes nothing.

1. Run `brain path` on its own. If it fails, no compartment is active: say so and stop.
2. Read `<vault>/00-home/top-of-mind.md` and, if it exists, today's `<vault>/diary/YYYY/YYYY-MM-DD.md`.
3. Run `brain worker list`. It shows, per worker, the session state (`working`, `waiting`,
   `needs-trust`, `gone`) and the brief's `status:`.
4. Reply briefly, in this order:
   - **Ready to collect**: workers whose brief says `done`. Put these first; they are what the
     user can close now (`brain-collect`).
   - **Needs you**: `needs-trust` (the user must attach and answer), `waiting`, and `blocked`
     workers with their `blocker:` line and how to reach them (`brain worker attach <slug>`).
   - **In flight**: `dispatched` and `working` workers, one line each.
   - **Gone**: workers whose session ended while unfinished; `brain worker revive --dry-run`
     shows what would be reopened.
   - **Today**: the Today items with their marks (`[ ]`, `[/]`, `[x]`, `[-]`), then this week's
     goals in one line each.
5. Leave out empty groups. Report only what the vault and `brain worker list` show.
