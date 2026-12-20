# FamLogic

A private, self-hosted hub for families and other groups: a shared calendar, tasks and chores, chat, the family map, meals, household upkeep, a family display for the TV, and Steward, an optional AI helper. One server, run by the household. No hosted service, AI account or Google service is required.

**Status:** version 1.0 is being designed and built here. It isn't ready to install yet. The current app is in [famlogic-prototype](https://github.com/Pretendgineering/famlogic-prototype).

## Documentation

- [`docs/FamLogic-Rebuild.md`](docs/FamLogic-Rebuild.md): the v1.0 specification. Product rules, the module and tool directory, acceptance checks and the build sequence.
- [`docs/STATUS.md`](docs/STATUS.md) and [`docs/Decisions.md`](docs/Decisions.md): where the build stands and every owner decision with its date.
- [`docs/Ideas.md`](docs/Ideas.md): ideas waiting for review, not yet part of the specification.
- [`docs/Repo-Split-Plan.md`](docs/Repo-Split-Plan.md): how this repository relates to the prototype, and how releases stay separate until v1.0.

## Building

Continuous integration (`.github/workflows/ci.yml`) builds and tests every pull request.

```sh
# server (Go)
cd server && go vet ./... && go test ./... && go run ./cmd/famlogic

# web client (Svelte, TypeScript), using pnpm
cd web && pnpm install && pnpm run typecheck && pnpm test && pnpm run build
```

## Contributing

FamLogic is built by several AI agents working with the owner. [`AGENTS.md`](AGENTS.md) holds the rules every agent follows, and [`docs/agents/Workflow.md`](docs/agents/Workflow.md) explains roles, tasks, branches, reviews and hand-offs.

## Licence

FamLogic is free software under the [GNU Affero General Public License v3.0](LICENSE).
