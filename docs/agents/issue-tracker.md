# Issue tracker: GitHub

**This file is English throughout**, sample blocks included.

Issues and specs for this repo live as GitHub issues. Use the `gh` CLI for all
operations; it infers the repo when run inside a clone.

Write issue titles and descriptions in **English**.

## Conventions

- **Create an issue**: `gh issue create --title "..." --body "..."`. Use a heredoc for multi-line bodies.
- **Read an issue**: `gh issue view <number> --comments`, filtering comments by `jq` and also fetching labels.
- **List issues**: `gh issue list --state open --json number,title,body,labels,comments --jq '[.[] | {number, title, body, labels: [.labels[].name], comments: [.comments[].body]}]'` with appropriate `--label` and `--state` filters.
- **Comment on an issue**: `gh issue comment <number> --body "..."`
- **Apply / remove labels**: `gh issue edit <number> --add-label "..."` / `--remove-label "..."`
- **Close**: `gh issue close <number> --comment "..."`

Use a concise descriptive title with no Conventional Commit prefix.

## Verify before filing

A ticket that says how the system behaves today states only what its filer
checked. That covers a bug, a report of existing behaviour, and the
current-state part of a feature request ("there is no X today").

- Search first: open and closed issues, by symptom and by code symbol
  (`gh issue list --state all --search "<terms>"`;
  the default lists open issues only), and read the matches, not only their
  titles. If one matches, add the new evidence to it, or reopen it with
  that evidence, instead of filing a duplicate.
- Reproduce it, confirm it with a test, or at least read the code it cites
  yourself. A claim from another agent, a subagent, a review or a scanner
  is a lead until you have done one of these; it overstates or misreads
  often enough that filing it unchecked costs the reader more than it saves.
- A test confirms it only if you ran it, or it is committed and passed in
  CI. Another agent's throwaway test is still a lead: ask for it as a patch
  and rerun it.
- Reading the code is not enough on its own: also check that a user can
  reach it (a menu entry, route, permission or configuration that leads
  there). Unreachable code is a cleanup note, not a defect.
- Say which one you did: reproduced (with the steps), confirmed by a test,
  or read in the code only. A finding read in the code only says it was not
  reproduced and goes to triage (`docs/agents/triage-labels.md` when the
  repo has one).
- Cannot check it at all, for example a filer without the code or a test
  environment: say "not verified" plainly in the ticket, record where the
  claim came from, and send it to triage rather than guessing.
- Write impact and severity as observed. Anything beyond that, such as how
  many users it reaches, data loss, or a security consequence, is marked as
  inference or left out.
- The same applies to dismissing or closing a ticket: the comment states
  only what was checked.
- A security finding is filed confidential, describes the class of problem
  rather than a working payload, and waits for the developer's go-ahead.

## Description shape

1. Open with what a new user of the CLI would observe: the symptom or the
   request, in plain language. Skip file paths and function names unless
   the reader cannot otherwise locate the issue.
2. Add a visual GitHub renders inline — a terminal capture for wrong CLI
   output or a broken prompt, a Mermaid diagram for a Sync, Freshness, or
   Availability flow. In a Mermaid label, write a path parameter as `:id`, not `{id}`, and break lines with `<br/>`, not `\n`. Skip formats the description editor cannot render,
   such as a link to an external artifact or a raw HTML or SVG file.
   Upload it with the repeatable `--attach` flag
   (`gh issue create --attach './bug.png#The blocked sync output'`); alt
   text follows the path after `#`. Only when capture is genuinely
   impossible, leave `<!-- screenshot pending: <what it should show> -->`
   rather than omitting it silently.
3. Close with a collapsed technical section, so it does not push the
   human summary below the fold:

```markdown
<details>
<summary>Technical details</summary>

<everything an implementer needs — for example, suspected cause, related
code paths, repro commands, log excerpts, the Scope and skills.json
involved>

</details>
```

**No personally identifiable information in any attachment**; use test
data, masking, or cropping. A terminal capture carries the reporter's
username, home paths, and their real `~/.agents/skills.json`, so paste
output from a scratch Scope rather than from a live one. The capture
rules live in `docs/agents/verification.md`.

## Spec issues

An issue an agent will implement from carries a different shape, because
its reader is building rather than triaging. Acceptance criteria stay
above the fold; only background goes into `<details>`.

```markdown
<one paragraph: the observable outcome>

## Acceptance criteria

- [ ] <checkable statement about observable behaviour>
- [ ] <one per criterion; a reviewer can tick these without reading code>

## Scope

- In: <paths or areas>
- Out: <what this issue deliberately does not change>

## Verification

<how to prove it works, per docs/agents/verification.md; name the exit
code the change must produce where one applies>

<details>
<summary>Technical details</summary>

<only background — for example, related code paths, prior art, log
excerpts, open questions>

</details>
```

Use the vocabulary `GLOSSARY.md` defines — Scope, Source, Availability,
Sync, Materialize, Freshness, Drift — so the issue, the tests, and the
code name the same things. Do not drift to the synonyms it lists under
_Avoid_.

An issue with unanswered open questions is not ready to implement. Say
so in the issue rather than letting an agent guess.

## Labels

This repo's own labels, read from `gh label list --limit 100`. `gh`
defaults to 30 and reports that page as the whole set, so a label past
the first page reads as absent. Nothing here invents a vocabulary; when a
label really is missing, that is a conversation with the maintainer, not
a label to create.

The five triage roles — `needs-triage`, `needs-info`, `ready-for-agent`,
`ready-for-human`, `wontfix` — are owned by
`docs/agents/triage-labels.md`. Read them there; they are not repeated
here.

- **Required on every new issue**: `needs-triage`.
- **Applied when it applies**: `bug`, `enhancement`, `documentation`,
  `question`, `accessibility`, `good first issue`, `help wanted`,
  `duplicate`, `invalid`.

Pull request labels are a separate mechanism: they drive release-note
sections, are applied automatically from the branch name, and are
documented in `docs/agents/release.md`. Do not apply them by hand to
issues.

## Pull requests as a triage surface

**PRs as a request surface: no.** _(Set to `yes` if this repo treats external PRs as feature requests; `/triage` reads this flag.)_

When set to `yes`, PRs run through the same labels and states as issues, using the `gh pr` equivalents:

- **Read a PR**: `gh pr view <number> --comments` and `gh pr diff <number>` for the diff.
- **List external PRs for triage**: `gh pr list --state open --json number,title,body,labels,author,authorAssociation,comments` then keep only `authorAssociation` of `CONTRIBUTOR`, `FIRST_TIME_CONTRIBUTOR`, or `NONE` (drop `OWNER`/`MEMBER`/`COLLABORATOR`).
- **Comment / label / close**: `gh pr comment`, `gh pr edit --add-label`/`--remove-label`, `gh pr close`.

GitHub shares one number space across issues and PRs, so a bare `#42` may be either: resolve with `gh pr view 42` and fall back to `gh issue view 42`.

The conventions for opening and shaping a pull request live in
`docs/agents/pull-request.md`.

## When a skill says "publish to the issue tracker"

Create a GitHub issue.

## When a skill says "fetch the relevant ticket"

Run `gh issue view <number> --comments`.

## Wayfinding operations

Used by `/wayfinder`. The **map** is a single issue with **child** issues as tickets.

- **Map**: a single issue labelled `wayfinder:map`, holding the Notes / Decisions-so-far / Fog body. `gh issue create --label wayfinder:map`.
- **Child ticket**: an issue linked to the map as a GitHub sub-issue (`gh api` on the sub-issues endpoint). Where sub-issues aren't enabled, add the child to a task list in the map body and put `Part of #<map>` at the top of the child body. Labels: `wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`). Once claimed, the ticket is assigned to the driving dev.
- **Blocking**: GitHub's **native issue dependencies**, the canonical, UI-visible representation. Add an edge with `gh api --method POST repos/<owner>/<repo>/issues/<child>/dependencies/blocked_by -F issue_id=<blocker-db-id>`, where `<blocker-db-id>` is the blocker's numeric **database id** (`gh api repos/<owner>/<repo>/issues/<n> --jq .id`, _not_ the `#number` or `node_id`). GitHub reports `issue_dependencies_summary.blocked_by` (open blockers only, the live gate). Where dependencies aren't available, fall back to a `Blocked by: #<n>, #<n>` line at the top of the child body. A ticket is unblocked when every blocker is closed.
- **Frontier query**: list the map's open children (`gh issue list --state open`, scoped to the map's sub-issues / task list), drop any with an open blocker (`issue_dependencies_summary.blocked_by > 0`, or an open issue in the `Blocked by` line) or an assignee; first in map order wins.
- **Claim**: `gh issue edit <n> --add-assignee @me`, the session's first write.
- **Resolve**: `gh issue comment <n> --body "<answer>"`, then `gh issue close <n>`, then append a context pointer (gist + link) to the map's Decisions-so-far.
