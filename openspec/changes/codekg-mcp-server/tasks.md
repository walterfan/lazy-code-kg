## 1. Service Layer Refactor

- [ ] 1.1 Define `internal/service.CodekgService` with `Index`, `Query`, `Graph`, `GetEntity`, `ListRepos`, `Parsers`.
- [ ] 1.2 Migrate CLI command handlers to call `CodekgService` methods rather than wiring stores/parsers directly. Behavior is unchanged.
- [ ] 1.3 Define a `Reporter` interface for progress; provide `StdoutReporter` (CLI) and `NoopReporter` (MCP / tests).
- [ ] 1.4 Update existing CLI tests to use the new service-layer entry points.

## 2. MCP Server Wiring

- [ ] 2.1 Decide MCP transport: pick a Go MCP SDK if stable; otherwise implement a minimal stdio JSON-RPC 2.0 loop in `internal/mcp`.
- [ ] 2.2 Implement `internal/mcp/Server` that registers tool handlers and reads/writes JSON-RPC frames over stdin/stdout.
- [ ] 2.3 Wire `codekg mcp` to construct `CodekgService`, build the MCP server, redirect logs to stderr (or `log_path`), and run the loop.
- [ ] 2.4 Add a startup self-test that asserts no service-layer code path writes to stdout when invoked through MCP (test by capturing stdout in a subprocess test and asserting only valid JSON-RPC frames appear).

## 3. Tool Handlers

- [ ] 3.1 Implement `codekg_index` handler.
- [ ] 3.2 Implement `codekg_query` handler.
- [ ] 3.3 Implement `codekg_graph` handler.
- [ ] 3.4 Implement `codekg_get_entity` handler.
- [ ] 3.5 Implement `codekg_list_repos` handler.
- [ ] 3.6 Implement `codekg_parsers` handler.
- [ ] 3.7 Add per-tool tests using an in-memory MCP transport (or by calling handler functions directly): success path and at least one structured-error path.

## 4. Structured Errors

- [ ] 4.1 Define `internal/mcp/Error` with `Code`, `Message`, `Data` and helpers for each documented code.
- [ ] 4.2 Map service-layer errors to MCP error codes consistently in one mapper function.
- [ ] 4.3 Add tests asserting each documented code maps from the corresponding service-layer error.

## 5. Tool Schemas Documentation

- [ ] 5.1 Add `api/mcp/codekg_index.md`, `codekg_query.md`, `codekg_graph.md`, `codekg_get_entity.md`, `codekg_list_repos.md`, `codekg_parsers.md` with input/output schemas and example JSON-RPC frames.
- [ ] 5.2 Cross-link from `README.md` and `api/README.md`.

## 6. Documentation and Verification

- [ ] 6.1 Update `README.md` MCP section with `codekg mcp` examples and an Anthropic/Cursor/Claude Desktop client config snippet.
- [ ] 6.2 Update `AGENTS.md` to note `codekg mcp` is the canonical agent entry point.
- [ ] 6.3 Document the structured error code set and the stdout-cleanliness guarantee.
- [ ] 6.4 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`.
- [ ] 6.5 Run `openspec status --change codekg-mcp-server` and confirm apply-ready.
