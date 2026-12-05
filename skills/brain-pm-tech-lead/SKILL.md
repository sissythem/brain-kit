---
name: brain-pm-tech-lead
description: Run a larger piece of work with two coordinating sessions, a project manager and a tech lead, that dispatch and review workers while the user sets direction and merges. Use when the user says "PM and tech lead mode", "run this project unattended" or hands over a big task with many parts and a low cost of failure.
applies_to: project, personal
---

# brain-pm-tech-lead

Only for work where a mistake is cheap: internal tools, prototypes, greenfield projects. Not
for changes to a product with real users or to anything that touches customer data. Say so and
suggest hand-driven workers (`brain-dispatch`) when the work does not qualify.

## Roles

- **Project manager** (one worker): owns the task list, keeps work moving, dispatches workers,
  reports status to the user, raises what only the user can unblock (access, decisions, tools).
  Makes no technical decisions.
- **Tech lead** (one worker, on the most capable model): chooses the technology, splits the
  work into small independent tasks, and verifies every worker's output against its brief and
  the running code before it is called done. Thoroughness here is what makes the mode reliable.
- **Workers**: one task each, one small pull or merge request each.
- **User**: sets direction, answers the project manager, reviews and merges. Talks only to the
  project manager.

## Set-up

1. Write `<vault>/workers/<project>-pm.md` and `<vault>/workers/<project>-tech-lead.md` as
   briefs (format in `brain-dispatch`) that state the role above, the project goal, the other
   role's slug, and these rules:
   - talk to each other and to workers with `brain worker send <slug> "<message>"`;
   - new work goes through a brief and `brain worker start`; finished work through the
     `brain-collect` steps, with the tech lead doing the verification;
   - never merge, never deploy, never spend money; stop and ask the user for anything outside
     the project's own repository;
   - the project manager keeps `<vault>/workers/<project>-board.md` current: tasks, owner,
     state, pull or merge request, what is waiting on the user.
2. Launch both with `brain worker start`.
3. Tell the user to follow the board file and `brain worker list`, and to answer the project
   manager when it is `waiting`.

Stop the mode with `brain-collect` on each worker, the two coordinators last.
