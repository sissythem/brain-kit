---
name: brain-revive-workers
description: Bring back the active compartment's worker sessions after a reboot by resuming their own conversations, never by starting fresh ones. Use when the user says "revive the workers", "bring the workers back" or after a restart when brain worker list shows workers as gone.
---

# brain-revive-workers

1. Run `brain worker list`. Workers whose session ended show as `gone`.
2. Run `brain worker revive --dry-run` and show the user its verdict for each worker:
   - `would revive`: unfinished, its session ended;
   - `left closed`: its brief says `done`, `collected` or `parked`, so it stays closed;
   - `already running`: nothing to do.
3. Ask the user which to revive. On their yes, run `brain worker revive`. It resumes each
   worker's own conversation (`claude --resume` or `lumo --resume`) in a new tmux session, so the
   worker keeps everything it knew.
4. A few seconds later run `brain worker list` again. Report each revived worker's state; a
   `needs-trust` worker needs the user to attach and answer.

Never re-dispatch a gone worker from its brief instead: a fresh session would lose the work the
old conversation did. Never change a brief's `status:` here.
