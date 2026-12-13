# How agents work on FamLogic

Several agents build FamLogic at once: Claude Code and Codex write the code, a Hermes agent manages the project, and Paperclip runs and coordinates them. Taylor, the owner, decides and merges. This page is the shared way of working. The rules every agent must follow are in [`AGENTS.md`](../../AGENTS.md).

## Roles

| Role | Who | Does | Never does |
|---|---|---|---|
| **Owner** | Taylor | Makes product decisions, approves slices to start, merges pull requests, approves releases. | — |
| **Project manager** | Hermes agent | Turns approved slices into tickets, assigns them, tracks status and dependencies, keeps the order of work, collects owner questions and presents them one at a time, does the first pass over `docs/Ideas.md` (suggests fits v1.0, later or doesn't fit for each idea, and brings only the close calls to the owner; see the process in that file), keeps spec §11, §13 and §14 up to date with the owner's answers. | Write product code, merge, decide product questions, start a slice the owner hasn't approved. |
| **Builder** | Claude Code, Codex | Builds one ticket at a time: code, tests and the spec changes that go with them, in one pull request. | Merge, push to `main`, change another builder's open branch, edit owner-only spec sections. |
| **Reviewer** | The other builder | Reviews each pull request against the spec and the checklist before the owner sees it: Codex reviews Claude Code's work, and Claude Code reviews Codex's. | Approve on GitHub on the owner's behalf, push to the branch under review. |

## Where things live

- **What to build:** the spec. Slices S00–S37 and their exit checks are in [§12.9](../FamLogic-Rebuild.md#slices); each workspace's build contract and acceptance checks say what "done" means.
- **Who is doing what, and status:** GitHub issues (mirrored in Paperclip tickets). Status is never written into repository files, because several agents editing one status table would keep colliding.
- **Questions for the owner:** GitHub issues with the `owner-question` label, using the Owner question form. The project manager presents them to Taylor one at a time and records each answer in spec §13.
- **Ideas:** [`docs/Ideas.md`](../Ideas.md), through pull requests or the Idea form.

## The life of a task

1. **Approved.** The owner approves a slice (or a milestone) to start. The project manager opens one issue per task with the Slice form: the slice ID, scope, the spec sections, dependencies and exit checks. Big slices are split into tasks of about a day's work each.
2. **Ready.** All dependencies are merged into `main`. The project manager labels it `status:ready`.
3. **Claimed.** The project manager assigns it to one builder (`agent:claude` or `agent:codex`) and sets `status:in-progress`. A builder doesn't take work nobody gave it.
4. **Built.** The builder branches from the latest `main`, builds, and opens a pull request early as a draft, with `Closes #<issue>`.
5. **Reviewed.** When checks pass, the builder marks it ready and the project manager asks the other builder to review (`status:review`). The builder fixes what the review finds.
6. **Merged.** The owner reads the summary and merges. The project manager closes the issue, unblocks what depended on it, and reports progress.

A task that hits a product question stops that part, opens an owner question linked to the task, and labels the task `status:blocked`. The rest of the task continues if it can.

## Branches and pull requests

- **Branch name:** `<agent>/<slice>-<short-topic>`, in lower case: `claude/s03-identity-pairing`, `codex/s08-web-shell`. If a session assigns its own branch name, use that and mention it.
- **One pull request per task.** Keep it to what the task names. Unrelated fixes get their own issue.
- **Always from fresh `main`.** If `main` moves, merge it into your branch; don't rewrite history others may have pulled.
- **The pull request template** must be filled in: what changed, the spec sections and decisions it implements, the review record line, the checks run with results, and anything left undone.
- **Draft until green.** Don't ask for review while tests fail.

## Working in parallel without collisions

The slice order allows several builders at once. These groups can run side by side once their dependencies are merged:

| Wave | Slices that can run in parallel | Waiting on |
|---|---|---|
| 1 | S00 | — |
| 2 | S01 | S00 |
| 3 | S02 · S03 | S01 |
| 4 | S04, then S05 | S03 |
| 5 | S06 · S07 · S23 · S30 | S05 (S06 also needs S02) |
| 6 | S08 · S13 · S18 · S19 · S21 · S28 · S29 · S35 | S07 or S06 |
| 7 | S09, then S10, S11, S12 · S14 · S15 · S16 · S17 · S20 · S27 · S31 | their listed dependency |
| 8 | S22 · S24 · S26 · S32 · S34 | their listed dependency |
| 9 | S25 · S33 | S24 |
| 10 | S36, then S37 | everything |

To keep parallel work from colliding:

- **Contracts first.** A task that changes the API changes `contracts/` first. If two open tasks need the same contract file, the project manager runs them one after the other.
- **Each task owns its files.** The issue names the folders it changes (for example `server/internal/chat/`, `web/src/chat/`, the Chat workspace in the spec). Anything shared outside that list needs a note in the issue before touching it.
- **Shared spec tables** (coverage, decision finder, glossary, contents) are changed only by the project manager, from notes in pull requests.
- **Generated code is never edited by hand** and is regenerated, not merged, when two branches touch it.

## Hand-offs

A builder that stops before a task is done (out of time, blocked, reassigned) leaves a hand-off comment on the issue:

```
Hand-off · <date> · <agent>
Branch: <name> at <commit>
Done: <what works, with checks that pass>
Not done: <what's left, in order>
Watch out for: <anything surprising>
Questions: <open owner questions, linked>
```

The next builder starts by reading it and the branch, not by starting over.

## Definition of done

A task is done when:

- its exit checks from §12.9 and the workspace's acceptance checks pass, with dated results in the pull request;
- every new permission is enforced on the server and has a test that tries to break it;
- the spec is updated in the same pull request, with a review record line;
- tests use only the Cedar and Lake synthetic groups;
- nothing publishes outside pre-releases, and app IDs end in `.dev`;
- the other builder has reviewed it, and the owner has merged it.

## Labels

| Label | Meaning |
|---|---|
| `slice` | A task from a build slice |
| `owner-question` | A product question only the owner can answer |
| `idea` | A proposed idea for `docs/Ideas.md` |
| `bug` | Something built doesn't match the spec |
| `spec` | A change to the spec alone |
| `agent:claude`, `agent:codex`, `agent:hermes` | Who it's assigned to |
| `status:ready`, `status:in-progress`, `status:review`, `status:blocked` | Where it is |
| `milestone:M0` … `milestone:M6` | Its milestone |

## Owner setup checklist

Things only Taylor can set up, outside the repository:

- [ ] Create the labels above (the project manager can do it with a token that allows it).
- [ ] Give each agent its own GitHub identity or token, limited to this repository, with permission to push branches and open pull requests, and nothing more. No admin rights, no access to secrets.
- [ ] Keep the "Protect Main" ruleset: pull request required, no force pushes, no deletion. No agent is on its bypass list.
- [ ] In **Settings → Actions → General**, set workflow permissions to read-only by default, and require approval to run workflows from outside contributors.
- [ ] Keep `FAMLOGIC_KEY*` signing secrets out of this repository until the release is approved.
- [ ] In Paperclip, point each agent at this repository and this page, and give the project manager the right to create and label issues.
