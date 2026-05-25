## Context

The structural relations in tier-1/tier-2 (`CONTAINS`, `IMPORTS`, `EXTENDS`, `IMPLEMENTS` for some languages) are file-local and therefore easy to emit during a single parse. Cross-file relations like `CALLS` need a target entity that may not yet exist when the call site is parsed. This change introduces a deferred resolution pass and the retrieval surface that uses it.

## Goals / Non-Goals

**Goals:**

- Bounded graph expansion that respects `--hops` and `--rel` filters.
- Explainable results: each graph-derived hit lists its seed entity, hop distance, and traversed edges.
- Two-phase indexing that doesn't break the existing single-pass `codekg index` for users who don't need graph retrieval.
- Best-effort `CALLS` resolution by name and qualified-name suffix match (no full type inference).

**Non-Goals:**

- Full type inference. We resolve `obj.method()` syntactically by name; ambiguities surface multiple candidate edges with weight < 1.0.
- Dynamic dispatch resolution.
- Pointer / reference analysis.
- Cross-language call resolution (FFI).

## Decisions

### Two-phase indexing

`codekg index --resolve` runs in two phases:

1. Phase 1 (existing tier-1 behavior): parse and persist entities + intra-file relations.
2. Phase 2 (new): scan `relations_unresolved`, look up target entities by name + scope rules, write resolved edges into `relations`, and clear matching staging rows.

`codekg index` without `--resolve` skips phase 2 (faster, smaller graph). The resolver can also be re-run standalone: `codekg resolve <repo>`.

Alternative considered: do resolution in one pass with a forward-reference queue. Rejected: adds parser-side complexity and prevents callers from inspecting unresolved edges separately during debugging.

### Unresolved relations staging

```sql
CREATE TABLE relations_unresolved (
  source_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
  target_name TEXT NOT NULL,        -- the textual reference at the call site
  target_qualified TEXT,            -- e.g. "fmt.Println" when import alias resolution is local
  type TEXT NOT NULL,               -- CALLS | EXTENDS | IMPLEMENTS
  context TEXT,                     -- short snippet for debugging
  created_at DATETIME NOT NULL,
  PRIMARY KEY (source_id, target_name, type)
);
```

### Resolution rules

For each unresolved row, the resolver tries in order:

1. **Exact qualified-name match** within the same repo.
2. **Suffix match** on `qualified_name` (e.g., `Println` matches `fmt.Println`) scoped to the source file's imports.
3. **Name match** anywhere in the repo (lowest confidence; weight 0.5).

Multiple candidates produce multiple edges, each with `weight = 1.0 / candidate_count` and `context` noting the rule that matched. No match leaves the row in `relations_unresolved` for inspection; the index summary reports `unresolved_relations: N`.

### Query intent parser

```go
type QueryIntent struct {
    OriginalQuery string
    IntentType    string   // search | explain | impact | trace
    Entities      []string // candidate entity names
    Keywords      []string
}
```

Heuristics (no LLM in this change):

- `who calls X` / `what depends on X` / `impact of X` → `impact`
- `how does X work` / `explain X` / `what is X` → `explain`
- `trace X` / `from X to Y` → `trace`
- everything else → `search`

Entity-name candidates are tokens matching `[A-Za-z_][A-Za-z0-9_.:]+` that also appear in the entities table (cheap pre-check via FTS on `qualified_name`).

### Graph retrieval

Inputs:

- Seed entity IDs from FTS or vector hits, OR an explicit `--entity` argument.
- `maxHops` (default 2).
- Optional `relationTypes` filter (default: all).

Algorithm: BFS over `relations` from each seed up to `maxHops`. Each visited entity is scored as `1.0 / (1 + distance)`. Direction is configurable: `--direction outgoing|incoming|both` (default `both`).

Results merge with FTS/vector via the existing RRF merger (`codekg-vector-embeddings`), now with three sources.

### `codekg graph` CLI

```
codekg graph --entity <id-or-name> [--hops N] [--rel CONTAINS,CALLS,...] [--direction both] [--json]
```

Output: a subgraph with `nodes` and `edges`, rendered as a table by default or JSON with `--json`. When `--entity` is a name with multiple matches, the CLI prints candidates and exits with a non-zero status, instructing the user to disambiguate by ID.

## Risks / Trade-offs

- **Best-effort `CALLS` resolution will be wrong sometimes.** Mitigation: store weight + context per edge; document that graph results are heuristic; surface unresolved counts.
- **Two-phase indexing is slower.** Mitigation: keep `--resolve` opt-in until cost benchmarks justify making it default.
- **Intent parser is brittle.** Mitigation: it's a hint only — the retriever still runs all enabled sources; intent biases ranking and column selection, not correctness.
- **Cross-file resolution at scale.** For repos with millions of edges, the resolver may be slow. Mitigation: batch lookups by `target_name`; add a `--limit-files` flag for incremental resolve.

## Migration Plan

`migrations/0004_graph.sql` adds `relations_unresolved` and any indexes. Existing tier-2 databases work; the first `codekg index --resolve` populates resolved edges. Rollback: drop `relations_unresolved`; resolved edges remain in `relations` (they're indistinguishable from intra-file edges).

## Open Questions

- Should we add `--rerank-with-llm` later? Out of scope for this change; the merger is RRF-only.
- Should `graph` emit Mermaid/Graphviz output for visualization? Default: yes, behind `--format mermaid|dot|table|json`. Tracked as a follow-up if not in initial implementation.
