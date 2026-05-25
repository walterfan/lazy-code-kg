## 1. CLI Foundation

- [ ] 1.1 Add CLI dependencies and create the root command under `cmd/codekg`.
- [ ] 1.2 Implement shared config loading for database path, parser options, LLM provider, embedding provider, and privacy filters.
- [ ] 1.3 Add `index`, `query`, `graph`, `repo list`, `repo show`, `repo remove`, and `mcp` command skeletons with help text.
- [ ] 1.4 Add command-level tests for required flags, invalid paths, and error output.

## 2. Repository Parsing

- [ ] 2.1 Implement ripgrep-backed file discovery with language, exclude path, max file size, and test-file options.
- [ ] 2.2 Add the first tree-sitter parser implementation for the initial supported language set.
- [ ] 2.3 Map parsed syntax nodes into `CodeEntity` records with stable IDs and source locations.
- [ ] 2.4 Extract initial `CodeRelation` records for file containment, imports, and language-supported relation hints.
- [ ] 2.5 Add parser tests using small fixture repositories.

## 3. Local Storage

- [ ] 3.1 Define SQLite schema migrations for repositories, entities, chunks, relations, FTS tables, and vector tables.
- [ ] 3.2 Implement store interfaces for repository metadata and transactional entity/relation/chunk writes.
- [ ] 3.3 Add sqlite-vec startup validation and vector insert/query operations.
- [ ] 3.4 Add full-text indexing and keyword search operations.
- [ ] 3.5 Add storage tests covering transactions, relation integrity, FTS search, and missing sqlite-vec behavior.

## 4. Indexing Workflow

- [ ] 4.1 Implement the index service that coordinates discovery, parsing, chunking, and storage.
- [ ] 4.2 Add incremental sync metadata for repository path, branch, last commit, and last sync time.
- [ ] 4.3 Print indexing progress and final counts for files, entities, relations, chunks, and errors.
- [ ] 4.4 Wire the CLI `index` command to the index service.
- [ ] 4.5 Add end-to-end indexing tests against a fixture repository and temporary SQLite database.

## 5. LLM Enrichment

- [ ] 5.1 Define LLM summary and embedding provider interfaces.
- [ ] 5.2 Implement provider configuration validation without exposing credentials in logs.
- [ ] 5.3 Implement dry-run reporting for content that would be sent to providers.
- [ ] 5.4 Generate and persist summaries for selected entities.
- [ ] 5.5 Generate and persist embeddings for selected chunks or entities.
- [ ] 5.6 Add tests with fake providers for summaries, embeddings, privacy filters, retries, and failure paths.

## 6. Hybrid Retrieval

- [ ] 6.1 Implement query intent parsing into `QueryIntent`.
- [ ] 6.2 Implement full-text retrieval with source scores.
- [ ] 6.3 Implement vector retrieval with source scores.
- [ ] 6.4 Implement graph expansion with max-hop enforcement.
- [ ] 6.5 Implement score merging, relevance threshold filtering, and result explanations.
- [ ] 6.6 Wire the CLI `query` and `graph` commands to retrieval services.
- [ ] 6.7 Add retrieval tests covering source toggles, hop limits, thresholds, and result explanations.

## 7. MCP Server

- [ ] 7.1 Add stdio MCP server command wiring that keeps protocol output on stdout and diagnostics on stderr.
- [ ] 7.2 Define MCP tools for repository indexing, code querying, entity lookup, and graph traversal.
- [ ] 7.3 Reuse CLI service-layer implementations for MCP tool handlers.
- [ ] 7.4 Return structured MCP errors for invalid paths, missing databases, unsupported languages, provider configuration failures, and retrieval failures.
- [ ] 7.5 Add MCP handler tests using in-memory or temporary test fixtures.

## 8. Documentation and Verification

- [ ] 8.1 Update `README.md` command examples after real CLI commands are implemented.
- [ ] 8.2 Update `AGENTS.md` with verified build, test, run, and MCP commands.
- [ ] 8.3 Add sample config files for local SQLite, parser filters, and LLM/embedding providers without real credentials.
- [ ] 8.4 Run `go fmt ./...`, `go test ./...`, and `go build ./...`.
- [ ] 8.5 Run `openspec status --change build-code-knowledge-base-cli` and confirm the change remains apply-ready.
