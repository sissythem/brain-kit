---
name: brain-standup
description: Write the standup from the active compartment's session notes and put it on the team's standup page (for example today's page in a Notion standup database, created if it does not exist yet). Use when the user says "standup", "update my standup", "what did I do yesterday" or "summary for standup".
applies_to: work
---

# brain-standup

The standup is written only from the vault, so it shows what the session, diary and meeting notes
record, and nothing the notes do not hold.

## 1. Gather

Run `brain path` on its own. Read:

- session notes (`<vault>/sessions/YYYY/MM/YYYY-MM-DD-*.md`) and diary files
  (`<vault>/diary/YYYY/YYYY-MM-DD.md`, "Shipped" lists) from the last working day (the most
  recent weekday before today) up to now;
- meeting notes (`<vault>/meetings/YYYY/MM/YYYY-MM-DD-*.md`) from the same days;
- the Today section of `<vault>/00-home/top-of-mind.md`.

## 2. Draft

Two short lists, in the style `standup.md` records (see below), or else short lines, one per
piece of work:

- **Yesterday**: what was done since the last working day: outcomes first, then work in
  progress ("continued <thing>"), reviews given and addressed, and "meetings" when there were
  any. A merge request or ticket is a link.
- **Today**: the Today items of top-of-mind, then anything a note's "State and next step" says
  comes next. Add "meetings" when the calendar or the notes show some.

Blockers, or work that needs someone, go as the last line of Today ("blocked: <what>, needs
<role>"). Report only what the notes hold: if a day has no session notes, say so and suggest
running `brain-persist` at the end of sessions. Never invent work.

## 3. Publish

Where the standup goes is set in `<vault>/00-home/standup.md`. If that file does not exist, ask
the user where they keep their standup, look at its structure (see below), and write the file.
Without an answer, show the draft and stop.

`standup.md` records where the standup lives and how a day's entry is laid out, in the user's
words. An example for a Notion database with one page per day (the details are invented):

```markdown
# Standup

- Tool: Notion
- Database: <link to the standup database>
- One page per working day, titled with the date, with a `Date` property set to the day
- Page body: "## Yesterday" and "## Today", each a bullet list
- Style: short lowercase lines, no full sentences
- When written: set `Status` to "Done"
```

Then, for Notion (fetch the data source schema first; use its exact property names):

1. Find today's page as `standup.md` describes. If there is none, **create it**, with the same
   title, properties and headings as the most recent page.
2. Write the draft into the page:
   - empty bullets are replaced;
   - **lines the user already wrote are kept**: add the new lines after them and drop any line
     that repeats one already there;
   - never touch other days' pages.
3. Set any status `standup.md` names.
4. Reply with the page link and the two lists as written.

For another tool, follow the same steps with what `standup.md` describes, and ask when a step
does not map.
