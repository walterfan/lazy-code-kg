## Why

The CLI surface from tiers 1–3 is useful for humans, but the project's stated goal is AI-agent workflows. This change implements the stdio MCP server that exposes the same service layer as the CLI: indexing, querying (FTS + vector + graph), entity lookup, graph traversal, and parser/repo metadata.

Stdio output discipline is the highest-risk part: any stray byte on stdout corrupts the JSON-RPC stream and breaks the agent client. This change establishes the logging discipline and the structured-error contract.

## What Changes

- Add an MCP server implementation in `cmd/server/` (or `cmd/codekg/mcp.go`) that runs over stdin/stdout when `codekg mcp` is invoked.
- Define MCP tools: `codekg_index`, `codekg_query`, `codekg_graph`, `codekg_get_entity`, `codekg_list_repos`, `codekg_parsers`.
- Reuse the CLI's service layer (no duplicated business logic). Each MCP handler is a thin adapter.
- Enforce stdout protocol cleanliness: redirect all logging to stderr or a configured log file; replace any `fmt.Println` in service code paths with structured logging that ignores stdout.
- Define structured MCP errors with `code` (string), `message`, and optional `data` for: invalid path, missing database, unmigrated database, unsupported language, embedding model mismatch, provider configuration missing, retrieval failure, graph disambiguation required, ambiguous entity reference.
- Document MCP tool schemas under `api/mcp/`.
- Add tests using an in-memory MCP transport and fixture databases.

## Capabilities

### New Capabilities

- `codekg-mcp-server` — stdio MCP server, tool registry, structured error contract, log discipline.
- `codekg-mcp-tools` — per-tool input/output schemas covering index, query, graph, get-entity, list-repos, parsers.

### Modified Capabilities

- `cli-codekg-foundation` — Modified so `codekg mcp` now runs the real server instead of the tier-1 "not yet implemented" stub.

## Impact

- Affected code: `cmd/server/` (or `cmd/codekg/mcp.go`), `internal/mcp/` (new package), `api/mcp/` (schema docs).
- New dependencies: an MCP Go SDK or a minimal hand-rolled JSON-RPC stdio loop. (Design picks based on what's stable at implementation time; if no Go MCP SDK is acceptable, a 200-line stdio JSON-RPC loop is the fallback.)
- No new network access. The server runs locally and shares the same SQLite database as the CLI.
- Privacy: same as the CLI for whichever tools are invoked. `codekg_index` never calls LLMs/embeddings. `codekg_query` calls the configured embedding provider only if vector source is enabled and the database has matching embeddings.
- Documentation: `README.md` MCP section; `api/mcp/*.md` schemas; `AGENTS.md` MCP run command.
