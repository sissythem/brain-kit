---
name: brain-monitor
description: Watch the active compartment's workers and their pull or merge requests and report only when something needs the user. Use when the user says "monitor the workers", "who needs me", "worker status" or asks for a status board of running work.
---

# brain-monitor

1. Run `brain worker list`. Session states: `waiting` (stopped, wants the user), `working`,
   `needs-trust` (the user must attach and answer), `gone` (session ended; see
   `brain-revive-workers`). The next column is the brief's `status:` (`dispatched`, `working`,
   `blocked`, `done`, `collected`, `parked`).
2. For each worker read the `blocker:` line and the Status section of its brief, and check its pull or merge request
   when it has one: review comments, failing checks, approval.
3. Report one line per item that needs the user, most urgent first: a question, a blocked
   worker, a `done` worker ready to collect, work ready for review, a failed check, a worker idle with nothing delivered.
   Say nothing about workers that are simply working.
4. When asked to keep watching, repeat on an interval with the `/loop` command and report
   only changes since the last pass.

Output for a status board: a table of slug, state, task, pull or merge request and what is
waiting on the user.
