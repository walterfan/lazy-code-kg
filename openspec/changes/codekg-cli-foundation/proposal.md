## Why

Lazy Rabbit Coder is currently a Go scaffold with model and parser interfaces but no runnable CLI. The earlier `build-code-knowledge-base-cli` proposal was too broad to implement as one slice. This change ships the smallest end-to-end vertical that proves the contract: `codekg index <repo>` parses Go source into entities, persists them in SQLite with full-text search, and `codekg query <text>` returns ranked keyword matches.

This unblocks every later change (multi-language, vector embeddings, LLM enrichment, graph retrieval, MCP) by establishing the CLI surface, config layer, storage schema, indexing pipeline, and test fixtures they will all reuse.

## What Changes

- Add a Cobra-based `codekg` CLI binary under `cmd/codekg/`.
- Add a config layer (file + flags + env) for database path, parser options, and privacy filters. LLM/embedding provider config is accepted but unused in this change.
- Add command skeletons: `index`, `query`, `graph`, `repo list|show|remove`, `mcp` (the latter three return a clear "not yet implemented" error in this change but exist with help text).
- Implement file discovery with `rg` shell-out when available and a pure-Go fallback (`doublestar` + `.gitignore`) when not.
- Implement a Go-only tree-sitter parser that emits `CodeEntity` and `CodeRelation` records for packages, files, functions, structs, interfaces, methods, with `CONTAINS` and `IMPORTS` relations.
- Define stable entity IDs as `sha256(repoID + ":" + relPath + ":" + entityKind + ":" + qualifiedName + ":" + signatureHash)[:16]`.
- Implement SQLite storage with explicit migrations for `repositories`, `entities`, `relations`, `chunks`, FTS5 virtual tables, and a `files` table for `content_sha256` + `mtime` incremental sync.
- Implement an indexing pipeline that diffs file hashes against the last sync, orphan-cleans entities/relations/chunks for changed/removed files, and reports counts.
- Wire `codekg index <path>` and `codekg query <text>` end-to-end with FTS5-only retrieval (vector and graph stay disabled in this change).
- Update `README.md` and `AGENTS.md` to reflect verified commands.

## Capabilities

### New Capabilities

- `cli-codekg-foundation` — `codekg` binary, config loading, command skeletons, error handling, and exit codes.
- `repository-go-parsing` — Go-only tree-sitter parser producing entities, `CONTAINS`/`IMPORTS` relations, and stable IDs.
- `local-codekg-storage-foundation` — SQLite schema with migrations, FTS5 keyword search, file-hash incremental sync; vector and embedding-metadata tables shipped as schema-only stubs.
- `codekg-index-workflow` — File discovery → parse → diff → transactional persist → progress reporting, plus the `index` CLI command.
- `codekg-keyword-query` — FTS5 keyword retrieval surfaced via the `query` CLI command with source-tagged results.

### Modified Capabilities

- None. No specs exist under `openspec/specs/` yet.

## Impact

- Affected code: `cmd/codekg/`, `internal/syncer/`, `internal/parser/`, `internal/store/`, `internal/retriever/` (FTS-only), `internal/model/` (small additions for file-sync metadata).
- New dependencies expected: `github.com/spf13/cobra`, `github.com/spf13/viper` (or stdlib + `flag`-only if we prefer minimal; design picks Cobra+Viper), `github.com/smacker/go-tree-sitter` with the Go grammar, `modernc.org/sqlite` (CGO-free) or `mattn/go-sqlite3` (CGO + FTS5), `github.com/bmatcuk/doublestar/v4`, `github.com/sabhiram/go-gitignore`.
- No network access introduced. No LLM or embedding calls. Source code does not leave the machine in this change.
- Documentation: `README.md` "Planned CLI shape" section becomes "Verified CLI" for `index` and `query`; `AGENTS.md` gains build/test/run commands.
- Privacy: file content is read from disk and stored in a local SQLite database only.
