## Brain rules

{{if .AskBeforeNoting}}- **Ask before noting.** This vault's notes reach its main branch unreviewed. Before the first
  write of a session (a note, top of mind, knowledge or the backlog), ask the user once whether
  to keep this session. If they say no, write nothing in the vault for it. A worker session does
  not ask.
{{end}}- Search this brain with `brain search "<query>"` (add `--project <slug>` to narrow it) before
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
- Never write notes for this work outside {{.Vault}}.

## Where content from this compartment may go

{{.FlowRules}}
