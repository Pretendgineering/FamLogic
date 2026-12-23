# How agents work on FamLogic

Taylor, the owner, directs the work. The builder merges its own pull requests once checks pass. For now Claude Code is the only builder, working in sessions Taylor starts. Codex or other builders can join later for feature additions, and a project manager agent can be added again if it's wanted; nothing here depends on either. This page is the shared way of working. The rules every agent must follow are in [`AGENTS.md`](../../AGENTS.md).

**Owner-directed mode (current).** There is no project manager agent and no external tracker. Taylor says which slice to start, in the session or on the issue, and that is the approval. The builder does the small amount of coordination work itself (opens and labels issues, raises owner questions, keeps the shared spec tables current) and never treats its own review as the owner's approval.

## Roles

| Role | Who | Does | Never does |
|---|---|---|---|
| **Owner** | Taylor | Makes product decisions, approves slices to start, approves releases, changes rulesets and repository settings. Can read, comment on or revert any pull request. | — |
| **Builder** | Claude Code now; Codex or others later | Builds one task at a time: code, tests and the spec changes that go with them, in one pull request. Opens and labels the issues for an approved slice, raises owner questions as issues, and records the owner's answers in the pull request that needs them. | Push to `main`, change a ruleset, change another builder's open branch, start a slice the owner hasn't approved, decide product questions, edit owner-only spec sections (propose changes in the pull request description). |
| **Reviewer** | A second builder when there is one | Reviews each pull request against the spec and the checklist before the owner sees it. | Approve on the owner's behalf, push to the branch under review. |
| **Project manager** | Not in use. Optional later (a Hermes agent was planned) | If added: turns approved slices into tickets, tracks status, presents owner questions one at a time, and keeps spec §11, §13 and §14 and the shared tables up to date. | Write product code, merge, decide product questions. |

While there is a single builder, the pull request template's reviewer line says "none yet (single builder)". A builder may run its own review tools and report the results, but that is not a second review and not an approval. The builder merges when checks pass.

## Where things live

- **What to build:** the spec. Slices S00–S37 and their exit checks are in [§12.9](../FamLogic-Rebuild.md#slices); each workspace's build contract and acceptance checks say what "done" means.
- **Who is doing what, and status:** GitHub issues and their labels hold the live detail. [`docs/STATUS.md`](../STATUS.md) holds the short picture (slice states, what is next, working notes) so a new session can start from the repository alone, and [`docs/Decisions.md`](../Decisions.md) holds every owner decision with its date. Update both in the pull request that changes them. Slice progress goes in your own slice's file under `docs/status/` (one table row per slice; `tools/docs/status.sh` prints the table), and a new owner decision goes in its own file under `docs/decisions/`, so two slices never conflict on one shared table. Merge `main` first; if they disagree with GitHub, GitHub wins and the file gets fixed.
- **Questions for the owner:** GitHub issues with the `owner-question` label, using the Owner question form. The builder asks them in the session one at a time (and opens the issue so the question isn't lost) and records each answer in spec §13 in the pull request that needed it.
- **Ideas:** [`docs/Ideas.md`](../Ideas.md), through pull requests or the Idea form.

## The life of a task

1. **Approved.** The owner says which slice (or milestone) to start, and the builder notes that on the first issue ("Approved by Taylor, <date>"). The builder opens one issue per task with the Slice form: the slice ID, scope, the spec sections, dependencies and exit checks. Big slices are split into tasks of about a day's work each. Issues for later slices may be drafted ahead of time, without `status:ready`, so the plan is visible; they aren't started until approved.
2. **Ready.** All dependencies are merged into `main`, and the slice is approved. The builder labels the issue `status:ready`.
3. **Claimed.** The builder takes it (`agent:claude` or `agent:codex`) and sets `status:in-progress`. A builder doesn't take work that isn't approved and ready.
4. **Built.** The builder branches from the latest `main`, builds, and opens a pull request early as a draft, with `Closes #<issue>`.
5. **Reviewed.** When checks pass, the builder marks it ready (`status:review`). If a second builder exists, it reviews and the builder fixes what the review finds.
6. **Merged.** Once the pull request's checks pass and it has no conflict, the builder merges it with a merge commit (never a direct push to `main`), closes the issue, notes what it unblocks, and says what is next.

A task that hits a product question stops that part, opens an owner question linked to the task, and labels the task `status:blocked`. The rest of the task continues if it can.

## Branches and pull requests

- **Branch name:** `<agent>/<slice>-<short-topic>`, in lower case: `claude/s03-identity-pairing`, `codex/s08-web-shell`. If a session assigns its own branch name, use that and mention it.
- **One pull request per task.** Keep it to what the task names. Unrelated fixes get their own issue.
- **Always from fresh `main`.** If `main` moves, merge it into your branch; don't rewrite history others may have pulled.
- **Just before you merge, check `main` has not moved** since your last green run (`git fetch origin main && git log HEAD..origin/main`). If it has, merge it in and let checks run again. Two pull requests that each add something numbered (a migration) merge without a git conflict and can still break `main`; `tools/docs/migration-numbers.sh` checks migration numbers against the current `main` in CI. New database migrations are named for the UTC second they are made (`tools/ops/new-migration.sh <name>` makes the file, `20261223060500_name.sql`), so two people never take the same number; the older `0001` to `0083` stay as they are, and CI refuses a new four-digit one. A stamped migration that merges after a newer-stamped one still runs on a database that has the newer one. Merge with `tools/docs/merge-pr.sh <number>`: it re-checks the migration numbers against main as it is at that moment, needs every check green on the exact head, and asks GitHub to merge only if that head has not changed. `--dry-run` checks without merging.
- **The pull request template** must be filled in: what changed, the spec sections and decisions it implements, the review record file, the checks run with results, and anything left undone.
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

- **Contracts first.** A task that changes the API changes `contracts/` first. If two open tasks need the same contract file, they run one after the other.
- **New API fields are optional.** A field added to an existing schema is left out of `required`; the generated Android models then default it and no hand-built test model in another open pull request breaks when the two meet on main. `tools/contracts/check.sh` (the contracts CI job) fails a change that makes an existing schema's field newly required, unless that schema carries `x-allow-new-required: "why"`. A reader treats a missing value as empty.
- **Each task owns its files.** The issue names the folders it changes (for example `server/internal/chat/`, `web/src/chat/`, the Chat workspace in the spec). Anything shared outside that list needs a note in the issue before touching it.
- **Shared spec tables** (coverage, decision finder, glossary, contents) are changed by the builder in the pull request that needs the change, kept to the rows it touches. Two open pull requests that both need them go one after the other. Owner-only sections (Orientation, §11, §13 questions and §14) are never edited by a builder except to record an answer the owner has just given; otherwise the change is proposed in the pull request description.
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
- the spec is updated in the same pull request, with a review record (one file in `docs/reviews/`);
- tests use only the Cedar and Lake synthetic groups, and server tests open their database with `testdb.Open(path)` from `internal/testdb`, never `store.Open` plus `migrate.Up` (that migrates a fresh database for every test, about 2.7 seconds each under the race detector); `tools/docs/testdb.sh` checks it in CI;
- nothing publishes outside pre-releases, and app IDs end in `.dev`;
- a second builder has reviewed it, once there is one, and its checks pass. The builder then merges it; the pull request stays as the review trail, and Taylor can revert it.

## Labels

| Label | Meaning |
|---|---|
| `slice` | A task from a build slice |
| `owner-question` | A product question only the owner can answer |
| `idea` | A proposed idea for `docs/Ideas.md` |
| `bug` | Something built doesn't match the spec |
| `spec` | A change to the spec alone |
| `agent:claude`, `agent:codex` | Who it's assigned to |
| `status:ready`, `status:in-progress`, `status:review`, `status:blocked` | Where it is |
| `milestone:M0` … `milestone:M6` | Its milestone |

## Owner setup checklist

Things only Taylor can set up, outside the repository:

- [x] Labels above, created in the repository.
- [x] "Protect Main" ruleset: pull request required, no force pushes, no deletion.
- [ ] Check the ruleset's bypass list. Only the owner should be able to bypass it. Builders, including the Claude GitHub App, must not be on it.
- [ ] In **Settings → Actions → General**, set workflow permissions to read-only by default, and require approval to run workflows from outside contributors. Builders can't change this setting.
- [ ] Keep `FAMLOGIC_KEY*` signing secrets out of this repository until the release is approved.
- [ ] When a second builder (Codex) is added: give it its own GitHub identity or token, limited to this repository, with permission to push branches and open pull requests, and nothing more. No admin rights, no access to secrets.
- [ ] Only if a project manager agent is added later: give it the right to create and label issues, and point it at this page.
