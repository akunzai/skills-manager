# Usage

## Discovery scopes

Add the repository root by default. Equivalent copies of a Skill are collapsed
and the conventional `skills/<name>` path is preferred:

```sh
skills add microsoft/azure-skills
```

For precise discovery or automation, append a collection path or pass `--path`:

```sh
skills add microsoft/azure-skills/skills
skills add microsoft/azure-skills --path skills
```

GitHub tree URLs also set the branch and discovery scope. If same-name Skills
have different contents, interactive Add asks which Source path to use;
non-interactive Add requires an explicit scope.

To see what a Source offers before declaring anything, add `--list` (`--json`
for scripts). It honors `--path` and `--branch` the same way and changes
nothing: no Config, Scope skills directory, or Agent directory is written.
A Source that offers no Skills is a state, not an error: Add states it
(`<Source> has no SKILL.md.`, or `<index URL> lists no Skills.` for a
well-known index), on stderr or, with `--list`, with the list on stdout, and
exits `1`, adding a `Next:` line naming a wider path when a subpath (from
`--path` or the Source itself) narrowed it.

```sh
skills add microsoft/azure-skills --path skills --list
```

## Well-known Sources

A publisher that serves an [Agent Skills Discovery](https://github.com/cloudflare/agent-skills-discovery-rfc)
index (v0.2.0) is a Source too. Name its site, or the index itself:

```sh
skills add https://redocly.com --list
skills add https://developers.cloudflare.com --skill agents-sdk
skills add https://example.com/docs/.well-known/agent-skills/index.json --list
```

A URL with no path, or one ending in `/.well-known/agent-skills/index.json`,
is a well-known Source; any other URL stays a git Source. Each Skill is
downloaded only once declared, verified against the digest its index names,
and an archive is unpacked only when every member is a plain file under its
root, with `SKILL.md` at the root, within 100 MiB. Anything else is refused
with exit `1` and nothing is written. Only `https://` is read, so `http://`,
an index without `$schema` (v0.1.0, which carries no digests), `--path`,
`--branch`, and `--url` are refused too. `skills sync` then works from the
Cache without network access, as for a git Source. A signed archive is
verified as in [Signed skills](SIGNING.md).

`skills outdated` revalidates the index on every run (with `If-None-Match` /
`If-Modified-Since` when the publisher sent validators; a `max-age` never
skips the request) and marks each declared Skill whose digest changed.
`skills update` downloads only those, and `skills diff <skill>` compares the
Scope copy with the refreshed Cache copy; the Cache keeps only the latest
artifact, so upstream and local changes are not told apart. When a declared
Skill leaves the index, Update reads the other entries' `SKILL.md` for one
whose `metadata.replaces` names it and follows that Rename; with none, the
Skill is reported as removed upstream and `skills rm` is the way out.

## Gist Sources

A GitHub Gist holding a `SKILL.md` is a git Source with one Skill at its root.
Name it by URL or by id:

```sh
skills add gist:<id>
skills add https://gist.github.com/<user>/<id>
```

It is declared as `gist.github.com/<id>`, whichever form named it, and Update
follows the Gist's latest revision. A revision or raw-file URL is refused with
exit `1`; a bare id without `gist:` is not taken for a Gist.

## Command Sources

Skills can also come from CLI commands (`--command`) rather than Git repositories or well-known indices. When a CLI tool prints its `SKILL.md` to stdout, use `--stdout` to capture it:

```sh
skills add hc --command "hc --skill" --stdout \
  --description "Run programs and coding agents in persistent, headless terminals with herdr-core (hc). Launch background tasks or agents, inspect state, and delegate tasks." \
  --check "which hc"
```

If the command output omits frontmatter, Skills Manager wraps it using `--description` (or falls back to the skill name). If the command output already contains YAML frontmatter, `--description` explicitly overrides its description, allowing users to disambiguate tool roles or add routing boundaries for AI agents.

## Global or project-local

Global is the default. Project mode keeps the declaration beside the code so a team can reproduce it after cloning.

| Scope | Command | Configuration | Installed skills |
| --- | --- | --- | --- |
| Global | `skills …` | `~/.agents/skills.json` | `~/.agents/skills/` |
| Project | `skills -p …` | `./.agents/skills.json` | `./.agents/skills/` |

`./` is the project root. Inside a git checkout, `skills -p` finds it the way git does: the nearest directory from the working directory up to the checkout's top that holds `.agents/skills.json` (or `skills.json`), else the checkout's top, so the commands work from any subdirectory. Outside a checkout it is the working directory.

```sh
skills -p init
skills -p add akunzai/agent-skills --skill agents-md
git add .agents/skills.json
```

Teammates restore the declared state with:

```sh
skills -p update
```

Update uses the Project Config to refresh its declared remote Sources in the shared Cache, then reconciles Project Skills from that Cache as `skills -p sync` would. Sync alone does the reconciliation without network access.

Materialized Project Skills are ordinary team-owned files. Commit `.agents/skills/` when every declared skill comes from a remote Source—those are real directories that commit cleanly. Keep it out of version control once a skill is declared from a local directory: that source is a path on one machine, and a git client without symlink support checks the committed link out as a text file instead of the skill.

## Control availability

Defaults cover the common case. Per-skill policy handles the exceptions without hand-editing JSON.

```sh
skills config
skills config set defaultAgents claude,continue
skills config set defaultAgents ""   # no agent links by default

skills agents agents-md
skills agents agents-md include continue
skills agents agents-md exclude claude
skills agents agents-md follow-defaults
```

Universal agents that read the central skills directory directly do not need links and are reported separately.

## Daily commands

| Intent | Command |
| --- | --- |
| See installed and configured skills | `skills ls` |
| Browse a Source's Skills before adding any | `skills add <source> --list` |
| Reconcile the selected Scope from its existing Cache | `skills sync` |
| Preview reconciliation | `skills sync --dry-run` |
| Inspect remote → Cache → Scope freshness | `skills outdated` |
| Show a remote skill's upstream and local changes | `skills diff <skill>` |
| Print the `SKILL.md` an Agent reads | `skills cat <skill>` |
| Print a remote Skill's `SKILL.md` without adding it | `skills use <source> [-s <skill>]` |
| Refresh remote Sources, then sync the Scope | `skills update` |
| Diagnose drift | `skills doctor` |
| Repair diagnosed health issues | `skills doctor --fix` |
| Declare untracked or agent-directory skills, keeping their content | `skills adopt` |
| Remove undeclared managed items | `skills prune` |
| Remove a skill | `skills rm <skill>` |
| Print or install AI agent guide | `skills guide [--install]` |

Every operational command accepts `-p` (or `--project`). Interactive terminals use standard Unicode marks, while redirected output and `TERM=dumb` fall back to plain text.

`skills ls` lists installed and configured skills. In the table view, `STATUS` distinguishes healthy skills (`Installed`), skills with a locally overridden description in `skills.json` (`Installed (override)`), and skills lacking description prose (`Installed (no desc)`). Structured consumers can use `skills ls --json`, which includes each skill's `description` and a boolean `descriptionOverridden` indicating whether an explicit local description was configured.

For remote Skills, the normal flow is `skills outdated`, then `skills update`. When nothing changed, Update prints one line and asks nothing, so it fits a shell startup file. Sync, including the one Update runs, protects known local changes and unknown baselines; inspect them first with `skills diff <skill>`, or explicitly overwrite with `skills sync --force`. `skills diff` shows what the Source changed since the copy was applied and what was changed locally; it reads the existing Cache unless `--fetch` refreshes the Source first, and exits `0` with nothing to show, `1` with differences, and `2` when it cannot compare. `sync --dry-run` is a non-mutating freshness gate: it reports what Sync would do without writing anything, and without running a skill's own commands.

`skills cat <skill>` prints a skill's `SKILL.md` exactly as it is on the Scope skills directory — the copy Agents read, local changes included — so it can be redirected or piped into an Agent (`skills cat my-skill | claude`). It reads any skill `skills ls` lists there, declared or Untracked, and only the Scope `-g`/`-p` selects. It exits `0` when it prints, `1` with nothing on stdout when the skill is not readable on disk (stderr names the next action, `skills sync` or `skills doctor`), and `2` when no skill has that name in the Scope.

`skills use <source>` prints one Skill's `SKILL.md` from a remote Source that is not declared — Git, Gist, or well-known, in the forms `skills add` takes, with `--path`, `--branch`, `--url`, and `--trust-cert` — so it can be piped into an Agent (`skills use owner/repo -s my-skill | claude`) without adding it. It declares nothing and touches no Scope; like `skills add --list`, it only refreshes the Cache. A Source with one Skill needs no `-s`; with several, `-s` names one. Only `SKILL.md` is printed, so a Skill that relies on its `scripts/` or `references/` needs `skills add`. A signed Skill is verified first and not printed if it does not verify; a keyless Signer is named on stderr and not recorded. It exits `0` when it prints, `1` with nothing on stdout when the Skill's signature does not verify or there is no `SKILL.md` (stderr says which), and `2` when the Source or the Sigstore trust root cannot be fetched, or for a usage error, such as several Skills and no `-s`. `-g`, `-p`, `--config`, and `--skills-dir` have no effect on it.

When upgrading from a legacy branchless Cache layout, `skills doctor --fix` removes affected Cache entries without touching the network; the next `skills update` fetches a branch-aware Cache in their place. Doctor does not run Sync automatically.

`skills update`, `skills sync`, `skills outdated`, and `skills doctor` share one set of exit codes: `0` when the Scope matches its Config, `1` when it does not, and `2` when the work could not be completed. A skill Sync deliberately left alone — protected local changes, an unknown baseline, an uncached Source — is reported as a blocked skill with a next action, and exits `1`. Only a genuine failure, such as a copy that did not complete or an agent path Sync does not manage, exits `2`. Doctor reads the same way: a finding it reports with a next action exits `1`, while Cache recovery artifacts or a repair that failed under `--fix` exit `2`. All of them report state and next actions rather than command errors.
