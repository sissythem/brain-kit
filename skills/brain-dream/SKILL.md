---
name: brain-dream
description: Read across recent session notes and turn recurring friction, patterns and open threads into concrete proposals, usually changes to the setup itself. Use when the user says "dream", "review the friction", "what keeps going wrong" or asks to improve how they work with agents; suited to a weekly run.
---

# brain-dream

1. Run `brain path` on its own. Read `<vault>/knowledge/dreams.md` if it exists: the date of
   the last dream and its watch list. No file means this is the first dream: read the last two
   weeks.
2. Read the "Friction" sections (and "Decisions", where a note has one) of the session notes
   since the last dream.
3. Group what recurs, counting the watch list as earlier occurrences: the same wrong
   assumption, the same thing explained twice, a tool quirk hit again, a step always
   forgotten, a thread left open in several notes.
4. For each group seen at least twice propose one concrete change and where it belongs:
   - about this compartment's work or systems: a note in `<vault>/knowledge/`;
   - about how this profile should behave: a line in `$CLAUDE_CONFIG_DIR/CLAUDE.md`;
   - about the machine or the brain skills themselves: a change to brain-kit (its skills or
     code), because it must outlive this compartment and must not carry this compartment's
     content.
5. Light hygiene: list knowledge notes that contradict or duplicate one another, notes whose
   facts have been replaced (stale notes mislead agents: propose correcting or archiving them),
   notes missing from `knowledge/README.md`, backlog lines older than a month, and `setup:`
   lines in the backlog (proposals a session could not put to the user). Also list sessions
   whose note was written only at the end, or that were compacted, as friction: the note should
   have been kept current.
6. Present the proposals and apply only the ones the user approves.
7. Always record the dream, even with nothing approved, by adding to `<vault>/knowledge/dreams.md`
   (create it when missing):

   ```markdown
   ## YYYY-MM-DD
   - Applied: <change and where>, or "nothing"
   - Declined: <proposal>
   - Watch list: <friction seen once, with the note it came from>
   ```

One occurrence is an anecdote: it goes on the watch list. Propose a change from the second
time on.
