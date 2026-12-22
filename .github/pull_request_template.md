## What changed

<!-- Plain words: what this does and why. Link the issue: Closes #… -->

## Spec

- Slice and task: <!-- e.g. S03 · pairing codes -->
- Decisions implemented: <!-- e.g. 06B, 02A -->
- Spec sections updated in this pull request: <!-- workspaces, §12 parts -->
- Review record (one file in `docs/reviews/`): `change ID · decision · sections touched · clients affected · privacy impact · stored-data impact · checks and evidence · remaining uncertainty`

## Checks run

| Check | Result | Commit · client · date |
|---|---|---|
| | PASS / FAIL / NOT RUN | |

## Review checklist

- [ ] Decision ID implemented, and no approved decision contradicted.
- [ ] Workspace Features, Functions and acceptance checks updated; owner lines preserved.
- [ ] Server-side check added for every new permission, with a test that tries to break it.
- [ ] Audience, preset, storage and test tables still agree.
- [ ] Group scoping covers caches, search, jobs, notifications, previews and Steward.
- [ ] New control documents its default, scope, editor and reset behaviour.
- [ ] Clients affected listed; unsupported cells give a reason and an alternative.
- [ ] Schema-upgrade and backup impact noted; restore still covers every store.
- [ ] Only Cedar and Lake synthetic data; no secrets; app IDs end in `.dev`; nothing published outside pre-releases.
- [ ] API changes made in `contracts/` first; generated code regenerated, not hand-edited.

## Left undone

<!-- Anything not finished, follow-up issues, owner questions raised. -->

## Agent

<!-- Which agent built this, and which reviewed it. -->
