## Why

By the end of `codekg-vector-embeddings` users have FTS + vector retrieval, but neither understands code structure. Graph retrieval lets a query like "what depends on Service.Start" walk the relation edges and return callers, callees, and related types — context that pure-text retrieval misses.

This change implements query-intent parsing, graph expansion bounded by hop count, additional cross-file relation types (`CALLS`, `EXTENDS`, `IMPLEMENTS`) for the existing parsers, and the `codekg graph` CLI command. It also extends `codekg query` to mix graph results into the RRF score.

## What Changes

- Add a query-intent parser that classifies queries as `search | explain | impact | trace` and extracts entity-name candidates and keyword tokens.
- Implement `RelationStore.Neighbors(entityID, relationTypes, maxHops)` for bounded graph traversal.
- Implement `GraphRetriever` that takes seed entities (from FTS or vector) and expands by hop count, scoring by inverse hop distance.
- Wire `codekg graph --entity <id-or-name> [--hops N] [--rel TYPE,...]` to print the resulting subgraph.
- Extend `codekg query` to include graph-expanded results in the RRF merger when `--graph` is enabled or `--max-hops > 0`.
- Extend the Go and multi-language parsers to emit cross-file `CALLS` (best-effort, syntactic), `EXTENDS`, and `IMPLEMENTS` relations now that two indexing passes can resolve target IDs after entities are written.
- Add a two-phase index option (`codekg index --resolve`) that performs a second pass to resolve syntactic call/extends/implements targets to entity IDs once all entities are known.

## Capabilities

### New Capabilities

- `codekg-query-intent` — Natural-language query parsing into `QueryIntent` with intent type and entity/keyword extraction.
- `codekg-graph-retrieval` — `GraphRetriever`, bounded expansion, hop-distance scoring, integration with the RRF merger.
- `codekg-graph-cli` — `codekg graph --entity ... --hops N --rel TYPE,...` subcommand returning a printable subgraph.
- `codekg-relation-resolution` — Two-phase resolution of `CALLS`/`EXTENDS`/`IMPLEMENTS` relations after the entity table is fully populated.

### Modified Capabilities

- `codekg-keyword-query` — Modified to mix graph results into RRF when graph retrieval is enabled.
- `codekg-vector-retrieval` — Modified to mix graph results into RRF when graph retrieval is enabled.
- `codekg-index-workflow` — Modified to support `--resolve` second-phase relation resolution.
- `repository-go-parsing` and `repository-multi-language-parsing` — Modified to emit unresolved (target-by-name) CALLS/EXTENDS/IMPLEMENTS edges that the resolver will later bind to entity IDs.

## Impact

- Affected code: `internal/retriever/graph.go`, `internal/retriever/intent.go`, `internal/retriever/merger.go` (extend RRF), `internal/syncer/resolver.go`, `cmd/codekg/graph.go`, parser packages.
- New schema: a `relations_unresolved` staging table for the resolver pass; cleared after resolution.
- No new external dependencies. No new network calls.
- Performance: graph expansion is local SQL with indexed lookups; bounded by `--hops` (default 2).
