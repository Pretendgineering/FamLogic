# New API fields stay optional

**Date:** 22 December 2026. **Status:** Proposed, built, for Taylor to veto.

Main went red on Android twice when two pull requests that were each green met on main: a newly required response field (`sentTo` on polls, then fields on meetings) became a new required argument of a generated Kotlin model, and a test helper written in another open pull request built that model without it.

Choice: a field added to an existing API schema is optional (not in `required`), so the generated models default it and a missing value reads as empty. `tools/contracts/new-required.mjs`, run by `tools/contracts/check.sh` in the contracts CI job, compares `contracts/openapi.yaml` with main and fails a change that makes an existing schema's field newly required. A schema that truly needs it says so with `x-allow-new-required: "why"`. This costs no waiting, unlike requiring branches to be up to date, which restarts every pull request's checks on every merge.

Not done: a GitHub merge queue (a setting only Taylor can change) would also catch other clashes by running checks on the combined result; it is the option to turn on if clashes continue.
