## 1. Schema and Resolver

- [x] 1.1 Write `migrations/0004_graph.sql` adding `relations_unresolved` and indices on `(source_id, type)` and `(target_name, type)`.
- [x] 1.2 Implement `internal/syncer/Resolver` with the three-rule resolution (exact qualified, import-scoped suffix, repo-wide name).
- [x] 1.3 Wire `codekg index --resolve` to call the resolver after phase-1 indexing; add a standalone `codekg resolve <repo>` command.
- [x] 1.4 Add resolver tests: single-match weight 1.0, multi-match split weight, no-match preserved row, idempotent re-resolve.

## 2. Parser Updates

- [x] 2.1 Extend the Go parser to emit `relations_unresolved` rows for call expressions (function and method calls) and `IMPLEMENTS` (best-effort: noted on type assertions).
- [x] 2.2 Extend Java/Python/TS/C++ parsers to emit `relations_unresolved` rows for `CALLS`, `EXTENDS`, `IMPLEMENTS` per their respective grammars.
- [x] 2.3 Add per-language parser tests asserting unresolved-row contents for representative call/extend/implement sites.
  - Scope note: unresolved staging is implemented in the syncer from parser output plus source text, keeping the `LanguageParser` interface stable. This stages CALLS from function source ranges across languages and converts synthetic EXTENDS/IMPLEMENTS parser edges into unresolved candidates. Tests cover Go-style calls and synthetic EXTENDS staging.

## 3. Query Intent

- [x] 3.1 Implement `internal/retriever/IntentParser` with the heuristic classifier and entity-candidate validation against `entities_fts(qualified_name)`.
- [x] 3.2 Add unit tests covering each intent class (`search`, `explain`, `impact`, `trace`) and entity-candidate filtering.

## 4. Graph Retrieval

- [x] 4.1 Implement `internal/retriever/GraphRetriever` with BFS over `relations`, hop limit, type filter, direction option, and hop-distance scoring.
- [x] 4.2 Extend the RRF merger to accept a third source and include graph rank/distance in the result `Explanation`.
- [x] 4.3 Add retriever tests: hop-1 vs hop-2 sets, type filter, direction filter, three-source merge.

## 5. Graph CLI

- [x] 5.1 Implement `codekg graph --entity <id-or-name> [--hops N] [--rel TYPE,...] [--direction outgoing|incoming|both] [--json] [--format table|json|mermaid|dot]`.
- [x] 5.2 Implement entity resolution from `<id-or-name>`: exact ID match → exact qualified-name match → name-only match (disambiguation required if multiple).
- [x] 5.3 Implement table, JSON, Mermaid, and Graphviz/dot renderers.
- [x] 5.4 Add CLI tests: hop limit, JSON shape, ambiguity exit code.

## 6. Query Integration

- [x] 6.1 Extend `codekg query` with `--graph`, `--max-hops`, `--rel`, `--direction` flags; default `--max-hops=0` (graph disabled) to keep tier-2 behavior.
- [x] 6.2 When graph is enabled, use top-K FTS/vector hits as seeds and merge results via RRF.
- [x] 6.3 Add tests: query with graph enabled returns neighbors of top hits and explains them.

## 7. Documentation and Verification

- [x] 7.1 Update `README.md` with `graph` examples and `query --graph` examples.
- [x] 7.2 Update `AGENTS.md` with the `graph` and `resolve` commands.
- [x] 7.3 Document the heuristic resolver's limitations and the `relations_unresolved` debugging path.
- [x] 7.4 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`.
- [x] 7.5 Run `openspec status --change codekg-graph-retrieval` and confirm apply-ready.
