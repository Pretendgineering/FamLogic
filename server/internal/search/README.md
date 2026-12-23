# search

Universal Search (XC-SEARCH). There is no index on disk: each module supplies an `Adapter` that looks at its own records as the person (same read rules as its own screens), and the core fans out over the person's groups. Recent and saved searches keep only words and filters. Every adapter must pass `searchtest.Run`. See [the spec](../../../docs/FamLogic-Rebuild.md#xc-search).
