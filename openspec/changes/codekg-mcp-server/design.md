## Context

This change closes the loop on the original product goal: AI agents should be able to drive `codekg` over MCP. The hard part is not the protocol — it's keeping stdout protocol-clean across a service layer that was originally written for a CLI that prints freely.

## Goals / Non-Goals

**Goals:**

- Tools that map 1:1 to the CLI commands shipped by tiers 1–3.
- Strict stdout discipline: only JSON-RPC bytes ever go to stdout in `mcp` mode.
- Structured errors with stable codes that agent clients can switch on.
- Reuse of the CLI service layer; the MCP layer is an adapter, not a fork.
- Minimal external dependencies — prefer a small SDK or a hand-rolled JSON-RPC loop.

**Non-Goals:**

- HTTP/SSE MCP transports. Stdio only.
- Authentication/authorization. The server runs locally as the invoking user.
- Cross-repo aggregation in tools (each call targets one DB / one repo).
- Streaming partial results. All tools return complete responses.

## Decisions

### Tool surface

| Tool                    | Input                                                              | Output                                                |
|-------------------------|--------------------------------------------------------------------|-------------------------------------------------------|
| `codekg_index`          | `{repo_path: string, db_path?: string, resolve?: bool}`            | `{counts: {...}, repo_id: string}`                    |
| `codekg_query`          | `{text: string, limit?: int, sources?: ["fulltext","vector","graph"], max_hops?: int, db_path?: string}` | `{results: [{entity, chunks?, sub_graph?, score, explanation}]}` |
| `codekg_graph`          | `{entity: string, hops?: int, rels?: [string], direction?: string, db_path?: string}` | `{sub_graph: {nodes: [...], edges: [...]}}`           |
| `codekg_get_entity`     | `{entity_id?: string, qualified_name?: string, db_path?: string}`  | `{entity}` or disambiguation error                    |
| `codekg_list_repos`     | `{db_path?: string}`                                               | `{repos: [{id, name, abs_path, branch, last_sync}]}`  |
| `codekg_parsers`        | `{}`                                                               | `{parsers: [{language, extensions, relations}]}`      |

`db_path` defaults follow the same XDG cache rule as the CLI. When omitted, the server requires the client to have called `codekg_list_repos` and chosen one, or to provide `repo_path` (for `codekg_index`).

### Stdout discipline

- The `mcp` command sets the global logger to write to stderr (or to the configured `log_path`), with `level` from config.
- Service-layer code that previously used `fmt.Print*` for progress is converted to a `Reporter` interface; the CLI implements it as stdout writes, the MCP server implements it as MCP `notifications/progress` messages (or no-ops if the SDK doesn't support progress).
- A startup self-test in `mcp` mode does `os.Stdout = os.Stderr`-style swap for any test paths, to catch regressions in CI.

### Structured error codes

| Code                              | When                                                        |
|-----------------------------------|-------------------------------------------------------------|
| `invalid_path`                    | Repo path missing, not a directory, or unreadable.          |
| `missing_database`                | DB file doesn't exist or has no `schema_migrations` row.    |
| `unsupported_language`            | File has no registered parser (informational, not fatal).   |
| `embedding_model_mismatch`        | Configured embedding model has no stored vectors.           |
| `provider_config_missing`         | Required `api_key_env` resolves to empty string.            |
| `retrieval_failed`                | Underlying SQL/vec/graph error.                             |
| `entity_ambiguous`                | `entity` argument matches multiple entities by name.        |
| `entity_not_found`                | `entity` argument matches no entity.                        |
| `not_implemented`                 | Reserved for future tools.                                  |

Each error includes `data` with the relevant context (e.g., the offending path, the candidate IDs for `entity_ambiguous`).

### Service-layer reuse

```go
// internal/service: thin facade used by both CLI and MCP.
type CodekgService interface {
    Index(ctx context.Context, req IndexRequest) (IndexResult, error)
    Query(ctx context.Context, req QueryRequest) (QueryResult, error)
    Graph(ctx context.Context, req GraphRequest) (SubGraph, error)
    GetEntity(ctx context.Context, ref EntityRef) (CodeEntity, error)
    ListRepos(ctx context.Context, dbPath string) ([]Repository, error)
    Parsers(ctx context.Context) ([]ParserInfo, error)
}
```

CLI commands and MCP handlers are both thin adapters around this interface. This is the deepest refactor in this change.

### MCP SDK choice

We pick at implementation time based on what's stable. Candidates:

1. `github.com/modelcontextprotocol/sdk-go` (if available and stable).
2. A hand-rolled JSON-RPC 2.0 stdio loop over `bufio.Scanner` (~200 LOC, no external dep). Sufficient for tools-only usage.

Either way, the `internal/mcp` package wraps the SDK so swapping is a one-package change.

## Risks / Trade-offs

- **Stdout pollution regressions** are silent until an agent client breaks. Mitigation: the startup self-test plus a CI test that runs `codekg mcp` in a subprocess and asserts stdout contains only valid JSON-RPC frames.
- **Tool schemas drift from CLI flags.** Mitigation: shared types under `internal/service` derived from the same struct definitions; tests cover round-trips between CLI args and MCP tool inputs.
- **Service refactor is invasive.** Mitigation: tier-1's CLI commands already delegate to small services; this change consolidates them but doesn't rewrite parsers/store/retriever.
- **MCP SDK unavailability.** Mitigation: hand-rolled fallback is documented as Plan B in design; ~200 LOC is tractable.

## Migration Plan

No schema migration. Code refactor only. Rollback: revert the `cmd/codekg/mcp.go` registration and the `Reporter` interface; CLI still works.

## Open Questions

- Should `codekg_query` accept a `repo_id` as well as `db_path`? Default: yes; `repo_id` is required when a DB contains multiple repos (rare but possible).
- Should we expose `codekg_embed` and `codekg_enrich` as MCP tools too? Default: defer; those involve external API calls and per-deployment cost decisions; safer to require humans to invoke them via the CLI.
