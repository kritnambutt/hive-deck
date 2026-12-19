# Learning

The office learns from your chats by itself: the mistakes its sessions make, how you want work done, and what each project needs. Every new session reads the lessons, and the office drafts changes to the rules, the project's AGENTS.md, skills and workflows that you look at line by line before anything changes. Open it in the harness's **Settings › Learning**.

## What's kept

- **What a chat teaches, by itself.** When your next message to a session reads as a correction (in Thai or English: "ไม่ใช่", "ไม่ตรง", "error", "ยังไม่ได้", "that's wrong", "I said…", "it still crashes") or as a standing wish ("ต่อไป", "ทุกครั้ง", "ควร", "ให้ดูก่อน", "from now on", "always", "next time"), the office looks at the exchange before it: what the session was asked, what it said back and which of its steps failed. A first message with a standing wish counts too. A small model (`claude -p --model haiku`, no tools, no project files) decides what it teaches: a **mistake** (an error, the wrong look or direction, something you had already said), a **preference** (how you want work done, like "show me a plan page before building a web page"), **know-how** about the project (what it's for, its kinds of work, its tools and checks), or nothing (a new request). It writes the lesson in your language and says whether it holds for **this project** or **every project**. It's kept at once, without asking, and a note says what was learned. A lesson already kept isn't kept twice. Messages that read as a plain new request never reach the model.
- **A checker's `FAIL`.** Each time a verifier in a [workflow](workflows.md) says `FAIL`, the office keeps its report, the goal and the workflow. When the run ends still failing, the case is marked **Run ended failing**.
- **What you tell it.** In Settings › Learning, under **Tell Learning what to improve**, an admin says in their own words (typed or dictated) what should work differently, and it's kept as a lesson.

Each case gets a one-line lesson at once: the first line of the report that says something. A small model (`claude -p --model haiku`, no tools, no project files) then writes a better one in the background, and it replaces the first if it comes back.

Cases are kept per floor, in `<floor data>/learn/cases.json`, the newest 200; lessons for every project in the office's `<data>/learn/everywhere.json`. Sessions outside any project (the no-project floor) learn the same way. **Set aside** stops one from being used without deleting it.

## Lessons in every session

Every new session, whatever its agent (Claude Code, Codex, Antigravity and the rest), gets the floor's 8 newest lessons and the 6 newest for every project after the office's rules, under "Learned from earlier sessions". **Set aside** takes one out of them.

## Changes to look at

Lessons in a session's rules are quick, but the lasting place for them is the text agents read for that kind of work. After each new lesson (or on **Draft a change from the lessons now**), the small model picks the one place the newest lessons belong and writes its whole new text:

- **Rules** the office keeps for this project or every project: `custom/rules/learned.md` in the floor's or the office's data folder, beside your own rules files, so every session reads it.
- **AGENTS.md** in the project's folder, which Claude Code, Codex and Antigravity read (about this project: what it is, its tools, test before done).
- **A skill**, rewritten as a whole the way **Rewrite** does it.
- **A workflow's guidance**, like the web workflow's steps (for example, a plan page for approval before building). A built-in workflow changed this way is saved as your own copy, for this project or for every project.

Settings › Learning shows each one under **Changes to look at**: where it goes, why, the lessons it came from, and the change line by line (removed lines red, added ones green, unchanged stretches folded). Nothing is written until an admin presses **Apply**; **Set aside** drops it, and **Undo** on an applied one puts back what was there. When the place changed since the draft, Apply and Undo leave it alone and say so. The lessons a change came from aren't drafted from again, whether it was applied or set aside. A floor keeps its newest 30 in `<floor data>/learn/proposals.json`.

## Right in the chat

A change drafted from what you said in a session's chat is drafted at once from that lesson alone, and shows under that chat as a **Learning wants to improve this** card: where it goes, the change line by line, and **Apply this change** / **Not now**. A lesson kept with no change to draft shows as a line there too. The card stays under the chat for three hours; Settings › Learning shows the same change.

## Talking to Learning

You don't write lessons or edits line by line. In **Tell Learning what to improve** (Settings › Learning) you say what to improve; it keeps the lesson, drafts the change from it at once and answers with where it would go, and the change appears below with its diff. Under any change waiting for you (in Settings or in a chat's card) there's a box to say how you want it different: "also use real product names" redrafts it, and "put this in the project's AGENTS.md instead" moves it there and drafts it anew. What was said and Learning's answers stay on the change. The talk in Settings keeps its newest 30 lines while the office runs.

## Lessons in briefs

When a run starts, every worker's brief gets the workflow's guidance and then up to 6 lessons under "Mistakes made here before, so don't repeat them": the newest from runs of the same workflow, and notes that name no workflow.

## Rewriting a skill

Every skill the office gives workers is listed: the office's own (`agent-office`, `team-board`, the `swarm` ones, `github`, `agent-office-guide`), this computer's (`<data>/custom/skills`) and this project's (the same folder under the floor's data), as in **Settings › Skills**. An admin can have one rewritten from the floor's 12 newest cases, in one of two ways:

- **Rewrite and try now** (the fast path). The rewrite is live at once, on trial: new workers get it. **Keep** makes it the live version; **Undo** puts back the one before.
- **Rewrite and test first** (the eval loop). A judge compares the rewrite with what's live on each case, in turns with the two swapped so a judge that favours a side evens out. If the rewrite wins more cases than it loses it goes live; otherwise it waits as a candidate with its score, and **Use this one** makes it live anyway.

The rewrite is of the whole `SKILL.md`, never an appended list of lessons: lessons are merged into the section they belong to, wrong instructions are replaced and what they make redundant is dropped. The frontmatter stays as it was. A rewrite that comes back far longer than the skill (more than twice as long plus 4 KB) is refused. When none of the cases is about what the skill covers, it stays as it is.

Rewriting one of the office's own skills writes the new version to this computer's skills folder, where it takes the built-in's place. Every version is kept in `<data>/learn/skills/<name>/` (the newest 20, with whichever is live), so **Go back to this** can always return to an older one.

Only one rewrite or draft runs on a floor at a time; the next one waits for it (up to two minutes). Only admins can talk to Learning, set cases aside, rewrite or change versions; anyone on the floor can read the pane.
