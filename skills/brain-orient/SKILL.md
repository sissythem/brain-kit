---
name: brain-orient
description: Load deeper context from the active compartment's brain vault before starting a task. Use when the user asks "where was I", "what do we know about X", "catch me up", or when a task refers to earlier work, a decision or a meeting that is not in the session-start context.
---

# brain-orient

1. Run `brain path` to find the vault. If it fails, no compartment is active: say so and stop.
2. Read `<vault>/00-home/top-of-mind.md` and `<vault>/00-home/backlog.md`.
3. Run `brain search "<topic>" 10` with the task's key terms (project, person, system, ticket).
   Try two or three phrasings; the search is keyword based. When the task belongs to one
   project in `<vault>/00-home/projects.md`, narrow it with `--project <slug>`.
4. Read the notes that match, newest session notes first. When a note is a summary of a call or
   a document, go to the source under `<vault>/meetings/` (by `YYYY/MM/`) or the link it names before relying on
   a detail: summaries simplify.
5. Report what the brain holds in a few lines, with the note paths, and state plainly what it
   does not hold. Never fill a gap from general knowledge and present it as brain content.
   Never look in another compartment's vault to fill it either.
