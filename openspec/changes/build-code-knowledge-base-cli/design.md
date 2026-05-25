## Context

Lazy Rabbit Coder is currently a Go scaffold with core model contracts in `internal/model` and a parser boundary in `internal/parser`. The intended product is a command-line-first CodeKG tool that indexes a local repository, derives code entities and graph relationships, enriches them with LLM summaries and embeddings, stores them locally, and exposes the result to humans and AI agents through CLI and MCP stdio.

The closest reference is `async-code-mate`, but this project should stay smaller: no web UI, no remote service requirement, and no dependency on GitLab for the first slice. The local CLI and MCP server are the primary interfaces.

## Goals / Non-Goals

**Goals:**

- Provide an end-to-end local workflow: index a repository, persist the CodeKG, query it, and inspect graph context.
- Keep parsing, enrichment, storage, retrieval, and MCP serving as independently testable packages.
- Support privacy controls before any source text is sent to an LLM or embedding API.
- Use SQLite and sqlite-vec as the default local knowledge store.
- Keep the first implementation extensible enough to add more languages and providers without changing the user-facing CLI contract.

**Non-Goals:**

- Do not build a web UI in this change.
- Do not implement remote multi-user hosting, authentication, or authorization.
- Do not require GitLab, GitHub, or any network repository provider for the first indexing workflow.
- Do not build a full project knowledge base publishing pipeline in the first slice.
- Do not preserve compatibility with placeholder command names that have not shipped.

## Decisions

### Use Cobra-style CLI commands with package boundaries behind interfaces

The CLI should expose commands such as `index`, `query`, `graph`, `repo`, and `mcp`, while delegating behavior to internal packages. This keeps command parsing thin and makes parser, store, retriever, and MCP behavior testable without spawning processes.

Alternative considered: place all workflow logic inside `cmd/codekg`. That is faster initially but makes retrieval and MCP reuse harder.

### Use ripgrep for candidate file discovery and tree-sitter for syntax extraction

ripgrep is fast, respects common ignore files, and can provide a simple first filtering layer. tree-sitter then handles language-aware extraction of entities and relation hints. `ParseOptions` remains the language-agnostic boundary for exclude paths, max file size, test inclusion, and body inclusion.

Alternative considered: walk files in Go only. That avoids a process dependency but loses ripgrep's mature ignore and search behavior.

### Store durable data in SQLite with explicit schema migrations

SQLite keeps the tool local and easy to run. sqlite-vec stores embeddings beside relational metadata. Full-text search can use SQLite FTS tables, while graph relations stay in normal relational tables keyed by entity IDs.

Alternative considered: use a separate vector database and graph database. That adds operational complexity and conflicts with the command-line-first goal.

### Separate enrichment from parsing

Parsing must work offline and should produce deterministic entities, chunks, and relations. LLM summaries and embeddings run as a separate enrichment phase with explicit configuration, rate limiting, retries, and exclusion controls.

Alternative considered: call LLM APIs during parsing. That couples syntax extraction to network availability and makes tests slower and less deterministic.

### Use hybrid retrieval with source-specific scoring

Retrieval should keep vector, full-text, and graph expansion results source-tagged before final merging. This supports explainable results and lets users disable any retrieval source through `SearchOptions`.

Alternative considered: immediately merge everything into one opaque score. That is simpler but makes debugging ranking poor.

### Keep MCP stdio output protocol-clean

The MCP server must write only protocol messages to stdout. Logs, progress, and diagnostics must go to stderr or a configured log file to avoid corrupting MCP JSON-RPC streams.

Alternative considered: share CLI logging defaults. That is convenient but unsafe for stdio MCP clients.

## Risks / Trade-offs

- Source text could be sent to LLM or embedding providers unexpectedly -> require explicit enrichment configuration, exclusion paths, max file size, and dry-run reporting before network calls.
- sqlite-vec availability may vary by platform -> isolate vector storage behind a store interface and provide clear startup validation.
- tree-sitter language support can grow unevenly -> ship one or two languages first and expose supported languages through the parser interface.
- Hybrid ranking may be hard to tune -> return source scores and explanations in `RetrievalResult` for debugging.
- ripgrep may not be installed in some environments -> detect it at startup and provide an actionable error; a pure-Go fallback can be considered later.
- Large repositories can produce expensive indexing runs -> support incremental sync metadata, file size limits, ignore patterns, and progress reporting.

## Migration Plan

1. Keep existing model and parser interfaces as the baseline contracts.
2. Add CLI command skeletons that call package interfaces but return clear "not configured" errors where dependencies are missing.
3. Implement parsing and storage before LLM enrichment so indexing has a deterministic offline path.
4. Add enrichment and retrieval once persisted entities and chunks exist.
5. Add MCP stdio tools that reuse the same service layer as the CLI.
6. Update README examples from "planned CLI shape" to verified commands after command implementations land.

Rollback is straightforward before public release: remove incomplete command wiring or hide commands behind feature flags. For persisted databases, schema migrations should be additive during the first implementation slice.

## Open Questions

- Which source languages are required for the first tree-sitter implementation: Go only, or Go plus TypeScript/Python?

  A: Go, Java, Python, TS/JS and C++

- Which embedding provider should be the default example in config?

  A: like below
  ```
  curl https://$LLM_BASE_URL/embeddings \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $LLM_API_KEY" \
  -d '{
    "input": "The food was delicious and the waiter...",
    "model": "text-embedding-3-small",
    "encoding_format": "float"
  }'
  ```

- Should the CLI shell out to `rg`, or use a Go library fallback when `rg` is unavailable?
- What is the default database path: `.lazy-rabbit/codekg.db`, an XDG cache directory, or a user-specified path only?
- Which MCP tool names should be stabilized for external agent clients?
