# Review records

Every change that touches behaviour, design, settings, permissions, storage, Steward or a client adds one review record (spec §3). From 22 December 2026 each record is **one file here**, named for its change ID, holding one line in the same shape as the older records in the spec's §3 list:

`docs/reviews/S35-T9-2026-12-22.md`

```
- `S35-T9-2026-12-22` · [section](#anchor), CHECK-ID · sections touched: ... · clients affected: ... · privacy impact: ... · stored-data impact: ... · built: ... · not built: ... · QA: not marked passed
```

One file per change means two pull requests never edit the same lines, so the master specification stops conflicting on every merge. The records before this date stay in the §3 list. `tools/docs/reviews.sh` prints both together and CI fails a file whose name and ID differ or that holds more than one line.
