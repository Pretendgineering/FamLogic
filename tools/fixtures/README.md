# tools/fixtures

The seeded generator for the synthetic Cedar and Lake groups, and the real-data guard. Standard library only; its own Go module. Everyone in the fixtures is made up.

```sh
cd tools/fixtures
go test ./...
go run ./cmd/fixtures -seed 1 -out ../../contracts/fixtures/groups.json   # same seed, same bytes
go run ./cmd/guard -root ../..                                            # exit 1 on a finding
./check.sh                                                                # both, as CI will run them
```

- **Generator.** People, memberships and devices only; module records come in later slices (IDEA-400). Display names overlap across groups (Sam is two different people; Jules is one person with two membership IDs), as [spec §10.2](../../docs/FamLogic-Rebuild.md#test-design) requires.
- **Guard.** Fails on phone numbers, coordinates, email addresses and street addresses outside `vocabulary.json`, on names in fixture JSON that aren't in the vocabulary, and on files from a prototype data directory (`data/`, `*.db`, `*.sqlite`). Free text in docs and tests is checked by shape only, because a program can't tell an unknown first name from an ordinary word. Add made-up names to `vocabulary.json`.
