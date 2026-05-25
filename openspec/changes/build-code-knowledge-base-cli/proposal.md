> **SUPERSEDED 2026-05-07.** This change was too broad to implement as one slice (42 tasks across 6 capabilities and 5 languages). It has been split into six staged changes. Do NOT implement from this file.
>
> Replacement changes (apply in this order):
>
> 1. `codekg-cli-foundation` — `codekg` binary, config, command skeletons, ripgrep/Go-walk discovery, Go-only tree-sitter parser, SQLite + FTS, `index` + keyword `query` end-to-end.
> 2. `codekg-multi-language-parsers` — Java, Python, TS/JS, C++ parsers behind the same `CodeParser` interface.
> 3. `codekg-vector-embeddings` — sqlite-vec storage with model/dimension metadata, embedding provider, vector retrieval, score merging.
> 4. `codekg-llm-enrichment` — LLM summary provider, dry-run, privacy filters, opt-in `enrich` subcommand decoupled from `index`.
> 5. `codekg-graph-retrieval` — query intent parsing, graph expansion with hop limits, explanations, graph CLI.
> 6. `codekg-mcp-server` — stdio MCP command, tools, structured errors.
>
> Locked design decisions carried into the split:
>
> - Binary name: `codekg`
> - Default DB path: `$XDG_CACHE_HOME/codekg/<repo-hash>.db` with `--db` override
> - Stable entity IDs: `sha256(repoID + ":" + relPath + ":" + entityKind + ":" + qualifiedName + ":" + signatureHash)[:16]`
> - Incremental sync: per-file `content_sha256` + `mtime`; orphan cleanup on re-index
> - File discovery: shell out to `rg` when present; pure-Go `doublestar` + `.gitignore` walk fallback
> - `index` does NOT call LLMs/embeddings; enrichment is a separate `codekg enrich` subcommand
> - Embedding metadata: store `provider`, `model`, `dimension`, `content_sha256`, `created_at` per vector; reject queries when query embedding model ≠ stored model

## Why

AI agents need a fast local way to understand unfamiliar codebases without repeatedly rereading the same repository. Lazy Rabbit Coder should provide a command-line-first code knowledge base that parses repositories, stores entities and relationships, and exposes query tools through both CLI commands and MCP.

This change turns the current model/parser scaffold into an implementable product slice: index a repository, enrich it with LLM summaries and embeddings, persist it in SQLite/sqlite-vec, and query it with hybrid retrieval.

## What Changes

- Add a CLI entry point for indexing repositories, querying the knowledge base, inspecting graph neighborhoods, and running an MCP stdio server.
- Implement repository parsing with tree-sitter-backed entity extraction and ripgrep-backed file discovery/filtering.
- Persist repositories, entities, relations, chunks, summaries, embeddings, and sync metadata in local SQLite with sqlite-vec support.
- Add LLM enrichment for code summaries and embedding generation through configurable API providers.
- Add hybrid retrieval that combines full-text search, vector similarity, and graph expansion.
- Add MCP tools that expose indexing, querying, entity lookup, and graph traversal to AI-agent clients.
- Add documentation and tests for the first supported end-to-end workflow.

## Capabilities

### New Capabilities

- `cli-code-knowledge-base`: CLI workflows for indexing a repository, querying indexed code, inspecting graph context, and managing local repository metadata.
- `repository-code-parsing`: Repository discovery and tree-sitter parsing into code entities, chunks, and typed graph relations.
- `local-codekg-storage`: SQLite/sqlite-vec persistence for knowledge-base metadata, graph edges, full-text search, and embeddings.
- `llm-code-enrichment`: Configurable LLM summary and embedding generation for parsed entities and chunks.
- `hybrid-code-retrieval`: Query intent parsing, full-text/vector/graph retrieval, score merging, and explainable results.
- `mcp-codekg-server`: Stdio MCP server tools for AI agents to index and query the local code knowledge base.

### Modified Capabilities

- None. No existing specs are present under `openspec/specs/`.

## Impact

- Affected code:
  - `cmd/codekg/` for the CLI entry point.
  - `cmd/server/` for MCP server mode.
  - `internal/model/` for durable data contracts and possible schema additions.
  - `internal/parser/` for tree-sitter parser implementation.
  - `internal/syncer/` for repository scanning and incremental indexing.
  - `internal/enricher/` for LLM summaries and embeddings.
  - `internal/store/` for SQLite/sqlite-vec schema and repositories.
  - `internal/retriever/` for hybrid search and graph traversal.
  - `api/` for MCP tool schemas or API contracts.
- New dependencies are expected for Cobra, tree-sitter bindings and grammars, SQLite/sqlite-vec bindings, ripgrep invocation or compatible search helpers, and LLM/embedding API clients.
- Documentation impact includes `README.md`, `AGENTS.md`, and future command/reference docs under `docs/`.
- Privacy and security impact: source snippets may be sent to LLM or embedding providers, so filtering, exclusion patterns, max file size, and credential handling must be explicit before enrichment is enabled.
