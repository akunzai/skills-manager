# Pull requests

**This file is English throughout**, sample blocks included.

Write PR titles, descriptions, and comments in **English**.
**Git commit messages are English**, imperative, subject under 72
characters — they live in history and get searched by tooling.

## Preparing

- Work on a feature branch. Never prepare a request from `main`.
- **Name the branch with a category prefix.** It is the only input the
  release-note labeler reads: `feat/`, `fix/`, `docs/`, `ci/`, `build/`,
  `chore/`, `release/`, `refactor/`, `test/`, `perf/`. An unrecognized
  prefix leaves labels untouched. See `docs/agents/release.md`.
- Use a concise descriptive title with **no Conventional Commit prefix**.
  The title is what becomes the release-note entry, so write it for a
  reader. One request may also carry more than one kind of change, and
  it still gets one label.
- Run `mise run check` before opening anything. See
  `docs/agents/verification.md`.
- Open the request with the milestone of the release it targets
  (`gh pr create --milestone <version>`), and give its linked issue the same
  one. The `Require milestone` check fails without it. Pick the version by
  what the change does to users, not by its branch prefix: a fix that
  changes what an existing config does goes in the next minor release.
- Link a tracked issue with `Closes #<n>` only when merge should auto-close
  it. If there is no tracked issue, never leave an unlinked `Closes #` or an
  empty Related Issue heading in the description.
- **Do not open a request, draft included, without the developer asking.**

## Description shape

1. A plain-language opening: what changed and why, as a reviewer who did
   not write it would need it.
2. A visual the forge renders inline, chosen by what changed:

   | Change | Visual |
   | --- | --- |
   | Flow or state transition | Mermaid `flowchart` / `stateDiagram` |
   | Cross-service or API interaction | Mermaid `sequenceDiagram` |
   | Data model | Mermaid `erDiagram` |
   | CLI output, prompt, or README demo | Before/after terminal capture |
   | Multi-step interactive prompt | Short recording |
   | Engine or library only | None; test output instead |

   Pair before and after. At most one diagram unless it is such a pair.

   In a Mermaid label, write a path parameter as `:id`, not `{id}` — `{}`
   opens a rhombus node and fails the parse — and break lines with `<br/>`,
   not `\n`, which is not a line break inside a quoted label.

   Upload the file with the repeatable `--attach` flag —
   `gh pr create --attach './after.png#After'`, and the same flag on
   `gh pr edit` and `gh pr comment`. Alt text follows the path after `#`,
   and a path the body already references as `![alt](./after.png)` is
   rewritten to point at the uploaded asset. Only when capture is
   genuinely impossible, leave a named placeholder comment such as
   `<!-- recording pending: the add prompt with two sources -->`.
3. A collapsed technical trailer holding implementation notes, how it was
   verified, and lessons learned. A recording or screenshot stays in the
   visual above, even when it is the verification evidence.
   Skip affected paths — the forge's own diff view already shows those:

```markdown
<details>
<summary>Technical details</summary>

implementation notes, verification, lessons learned

</details>
```

**No personally identifiable information in any attachment**, whatever
you end up attaching. `docs/agents/verification.md`'s capture rules say
what that means here: a terminal capture carries the developer's
username, home paths, and their real skills configuration.

## Risk tier

Every request states its tier in one line, set by what the change
touches, not by who wrote it, such as `Risk: Low — fixes a typo in
docs/agents/verification.md`. With one
maintainer there is no second reviewer to give a higher tier a meaning.

| Tier | The change touches |
| --- | --- |
| Low | Documentation or tests only |
| Medium | Any other behaviour, any always-human path, or what a plain `git revert` would not undo, which also carries Merge confidence |

**Always-human paths**: `.github/workflows/`, `.github/release.yml`, `install.sh`, and `install.ps1` (users run them). A change touching one is
never Low.

**Enforced by the forge**: nothing yet. There is no `CODEOWNERS`, and the
default branch's rules block only deletion and non-fast-forward pushes. The
tier names the risk; it does not add a required approval.

An agent's or bot's approval never counts as a person's. On a request an
agent wrote, the person who directed the agent is its accountable author.

## Merge confidence

Add this section only when a plain `git revert` would not undo the change or
an external consumer is affected; otherwise omit it. A known risk is
mergeable when evidence and a mitigation cover it:

- **Risk**: what could go wrong and who notices — which users, consumers, or
  downstream systems — and how soon.
- **Evidence**: the tests, CI jobs, smoke output, or staging check that
  exercise the risky path. Confirm a CI job actually ran on this change; a
  job skipped by a path filter is no evidence.
- **Mitigation**: what limits the damage — a backup and restore path, a
  feature flag, a staged rollout, or written confirmation from whoever runs
  an external dependency.

With neither evidence nor mitigation, say so and keep the request a draft.

## Tests land with the behaviour

- **Product logic**: `internal/`, `cmd/`. A change here lands with its
  tests in the same request. `internal/cli/cli_test.go` and
  `internal/engine/sync_plan_test.go` are the two worked examples to
  follow.
- **Exempt**: `docs/`, `*.md`, `.github/`, `scripts/`, `website/`,
  `skills/`, `mise.toml`, `.goreleaser.yaml`, and dependency
  bumps with no behaviour change.
- **Structurally untestable** code — a terminal-only interactive path, a
  platform branch that cannot run on the developer's machine — is
  declared in the description, naming what covers it instead. For a
  prompt, that is the pane transcript from
  `docs/agents/verification.md`'s interactive-prompt section.

A user-visible change to CLI output, a prompt, or a command's exit code
lands with the assertion that pins it. The exit-code contract in
`docs/adr/0002-exit-codes-express-state.md` is behaviour, not
presentation.

No coverage threshold. The reviewer judges whether the new behaviour is
actually exercised.

## Review readiness

Nothing unverified enters review. `skills-manager` is a standalone CLI
with no deployed environment, so there is one order: verify locally per
`docs/agents/verification.md`, then open the request with the evidence.

State in the description which paths were verified and which were not,
with the reason. `verification.md`'s "Not verified" section lists what
this repo cannot cover from a single developer's clone; a change landing
in one of those areas says so.
