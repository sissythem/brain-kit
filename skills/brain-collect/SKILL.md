---
name: brain-collect
description: Reap a finished worker: check its work against reality, record the outcome, have it persist what it learned, then stop its session and clean up its workspace. Use when the user says "collect", "wrap up the worker" or a worker reports it is done.
---

# brain-collect

1. Read the worker's brief (`<vault>/workers/<slug>.md`): its `status:`, `blocker:` and Status
   section. `brain worker list` shows both the session state and the brief's status.
2. **Check the work against reality, not against the worker's report.** Open the pull or merge
   request and read the diff; confirm checks pass; confirm each point of the Goal is met. For
   anything beyond a small change, also have a fresh subagent review the diff against the Goal,
   giving it the code and the brief, not the worker's summary. Read the assumptions the worker
   recorded in its Status and put any the user should know about to them. If
   something is missing, send it back (`brain worker send <slug> "<what is missing>"`) and stop.
3. Decide by status:
   - `done`: the work is complete. Go on to step 4.
   - `blocked`: show the user the blocker and offer three choices.
     **Leave** keeps the session running and changes nothing.
     **Park** stops the session but keeps its branch and worktree; set `status: parked` and
     put the Today line back to `[ ]` with ` — parked: <why>`.
     **Close** is only for a blocker that is resolved: for a pull or merge request, confirm it
     is merged (`gh pr view` or `glab mr view`) before going on to step 4.
   - `dispatched` or `working`: the worker has not finished. Say so and stop.
4. Ask the worker to write back what it learned:
   `brain worker send <slug> "Use the brain-persist skill now, then say done."`
   Wait until `brain worker list` shows it waiting, then confirm its session note exists.
5. Mark the Today line in `<vault>/00-home/top-of-mind.md` `[x]` with the link, add the outcome
   to the Shipped list in `<vault>/diary/YYYY/YYYY-MM-DD.md`, and set `status: collected` in the brief.
6. Stop it: `brain worker stop <slug>`. If it used a worktree, remove the worktree only after
   confirming its branch is pushed and nothing is uncommitted; otherwise tell the user what is
   left there and leave it.
7. Add any follow-up the worker noticed to `<vault>/00-home/backlog.md`.

Never merge on the worker's behalf: a person reviews and merges.
