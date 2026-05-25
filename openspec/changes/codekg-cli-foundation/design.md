## Context

This is tier-1 of a six-change split (see superseded `build-code-knowledge-base-cli`). It establishes contracts that later changes (multi-language parsers, vector embeddings, LLM enrichment, graph retrieval, MCP server) will extend without breaking. The slice is intentionally narrow: one language (Go), one retrieval source (FTS5), no network calls.

## Goals / Non-Goals

**Goals:**

- Ship a runnable `codekg` binary with `index` and `query` working end-to-end.
- Lock in the CLI surface, config schema, storage schema, ID scheme, and incremental sync model so later changes don't have to renegotiate them.
- Keep parser, store, syncer, and retriever as independently testable packages with interface boundaries.
- Provide schema-level (not feature-level) headroom for vectors and embedding metadata so tier-2 doesn't need a destructive migration.

**Non-Goals:**

- No tree-sitter grammars beyond Go.
- No vector storage or sqlite-vec runtime usage (schema-only stubs).
- No LLM summaries, embeddings, or dry-run enrichment.
- No graph traversal in `query`; the `graph` command exists but returns "not yet implemented".
- No MCP server runtime; `mcp` command exists but returns "not yet implemented".
- No `repo list/show/remove` data behavior; commands exist but return "not yet implemented" except for what `index` writes.

## Decisions

### Binary name is `codekg`

Short, matches `cmd/codekg/`, and avoids confusion with the project/module name `lazy-rabbit-coder`. The README will document `codekg` as the CLI; `lazy-rabbit-coder` remains the project name.

Alternative considered: `lazy-rabbit-coder` as the binary. Rejected: too long for repeated CLI use.

### Default DB path is `$XDG_CACHE_HOME/codekg/<repo-hash>.db`

`<repo-hash>` is `sha256(absoluteRepoPath)[:12]`. Falls back to `$HOME/.cache/codekg/` when `XDG_CACHE_HOME` is unset. The `--db` flag overrides for tests and explicit placement. This avoids polluting indexed repos with `.lazy-rabbit/` directories.

Alternative considered: `<repo>/.lazy-rabbit/codekg.db`. Rejected: dirties the repo and complicates `.gitignore`.

### Stable entity ID scheme

```
id = sha256(repoID + "\x00" + relPath + "\x00" + entityKind + "\x00" + qualifiedName + "\x00" + signatureHash)[:16] (hex)
```

- `repoID = sha256(absoluteRepoPath)[:12]` — same as the DB filename hash, so IDs are scoped per repo and stable across rescans.
- `relPath` is forward-slash, lowercase on case-insensitive filesystems (we keep the original case but hash the lowercased form).
- `qualifiedName` is language-defined; for Go: `package.Type.Method` or `package.Func`.
- `signatureHash = sha256(normalizedSignature)[:8]` — included so two functions with the same name but different signatures (overloads, generics) get different IDs.
- 16 hex chars = 64 bits — collision risk negligible for any realistic repo size and keeps IDs short in CLI/MCP output.

NUL separator (`\x00`) is used so `qualifiedName` containing `:` doesn't collide with another field.

Alternative considered: UUID per entity. Rejected: not stable across rescans, makes diffs noisy.

### Incremental sync uses per-file `content_sha256` + `mtime`

A `files` table stores `(repo_id, rel_path, content_sha256, mtime, last_indexed_at)`. On re-index:

1. Walk repo, compute `content_sha256` for each candidate file.
2. Compare against `files`. Three sets: `added`, `changed`, `removed`.
3. For `changed` and `removed`, delete entities/relations/chunks scoped to those files in one transaction (cascades via FK).
4. For `added` and `changed`, parse and insert new entities/relations/chunks.
5. Update `files` rows; bump `repositories.last_sync`.

`mtime` is a fast pre-filter (skip hashing when mtime matches and size matches), but `content_sha256` is the source of truth.

Alternative considered: rely on `git log` since last commit. Rejected: doesn't work for non-git repos and dirty working trees.

### File discovery: `rg` with pure-Go fallback

At startup, the syncer probes `rg --version`. If present, shell out to `rg --files --null --hidden --no-messages` with language extension filters, then apply exclude globs, max file size, and test-file inclusion in Go. If absent, fall back to a `filepath.WalkDir` traversal that respects `.gitignore` via `sabhiram/go-gitignore` and applies the same filters.

Both paths use the same `Discoverer` interface so tests can inject either.

Alternative considered: require `rg`. Rejected: makes the tool fail on minimal environments (CI, containers) without an obvious value-add for small repos.

### SQLite via `modernc.org/sqlite` (CGO-free) with FTS5

`modernc.org/sqlite` is pure Go, ships FTS5, and avoids cross-compilation pain. Vector support comes later via a schema migration that loads sqlite-vec as an extension; tier-1 ships only the table shape so tier-2 doesn't need a destructive migration.

Alternative considered: `mattn/go-sqlite3`. Rejected for tier-1: CGO complicates contributor onboarding. Tier-2 may revisit if sqlite-vec only loads via CGO builds.

### Schema (tier-1, additive forward)

```sql
CREATE TABLE repositories (
  id TEXT PRIMARY KEY,         -- sha256(abs_path)[:12]
  name TEXT NOT NULL,
  abs_path TEXT NOT NULL UNIQUE,
  branch TEXT,
  last_commit TEXT,
  last_sync DATETIME,
  config_json TEXT
);

CREATE TABLE files (
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  rel_path TEXT NOT NULL,
  language TEXT NOT NULL,
  content_sha256 TEXT NOT NULL,
  size_bytes INTEGER NOT NULL,
  mtime DATETIME NOT NULL,
  last_indexed_at DATETIME NOT NULL,
  PRIMARY KEY (repo_id, rel_path)
);

CREATE TABLE entities (
  id TEXT PRIMARY KEY,         -- 16-hex stable ID
  repo_id TEXT NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
  rel_path TEXT NOT NULL,
  kind TEXT NOT NULL,          -- package|file|function|struct|interface|method|variable|constant
  name TEXT NOT NULL,
  qualified_name TEXT NOT NULL,
  language TEXT NOT NULL,
  start_line INTEGER NOT NULL,
  end_line INTEGER NOT NULL,
  signature TEXT,
  doc_string TEXT,
  body TEXT,                   -- nullable; populated only when ParseOptions.IncludeBody=true
  summary TEXT,                -- reserved for tier-3 enrichment
  metadata_json TEXT,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  FOREIGN KEY (repo_id, rel_path) REFERENCES files(repo_id, rel_path) ON DELETE CASCADE
);
CREATE INDEX idx_entities_repo_path ON entities(repo_id, rel_path);
CREATE INDEX idx_entities_kind ON entities(repo_id, kind);

CREATE TABLE relations (
  source_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
  target_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
  type TEXT NOT NULL,          -- CONTAINS|IMPORTS|... (full set used by later changes)
  weight REAL NOT NULL DEFAULT 1.0,
  context TEXT,
  PRIMARY KEY (source_id, target_id, type)
);
CREATE INDEX idx_relations_source ON relations(source_id, type);
CREATE INDEX idx_relations_target ON relations(target_id, type);

CREATE TABLE chunks (
  id TEXT PRIMARY KEY,
  entity_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
  chunk_index INTEGER NOT NULL,
  content TEXT NOT NULL,
  metadata_json TEXT,
  created_at DATETIME NOT NULL
);
CREATE INDEX idx_chunks_entity ON chunks(entity_id);

CREATE VIRTUAL TABLE entities_fts USING fts5(
  name, qualified_name, signature, doc_string, summary,
  content='entities', content_rowid='rowid', tokenize='unicode61'
);

CREATE VIRTUAL TABLE chunks_fts USING fts5(
  content,
  content='chunks', content_rowid='rowid', tokenize='unicode61'
);

-- Reserved for tier-2; created empty in tier-1 so future migrations are additive.
CREATE TABLE embeddings (
  owner_kind TEXT NOT NULL,    -- 'entity' | 'chunk'
  owner_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  dimension INTEGER NOT NULL,
  content_sha256 TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (owner_kind, owner_id, provider, model)
);
```

Triggers keep `entities_fts` and `chunks_fts` in sync with their content tables.

### Config layer

- File: `~/.config/codekg/config.yaml` with `--config` override.
- Env: `CODEKG_*` (e.g., `CODEKG_DB`).
- Flags override env override file.
- Schema includes `database.path`, `parser.exclude`, `parser.max_file_size_kb`, `parser.include_tests`, `parser.include_body`, `enrichment.llm.*`, `enrichment.embedding.*` (latter two parsed but not used in tier-1).

### Command surface (tier-1)

```
codekg index <path>            # implemented
codekg query <text>            # implemented (FTS-only)
codekg graph --entity <id>     # returns "not yet implemented (codekg-graph-retrieval)"
codekg repo list|show|remove   # returns "not yet implemented (codekg-cli-foundation tier-2)"
codekg mcp                     # returns "not yet implemented (codekg-mcp-server)"
codekg --version
codekg --help
```

The deferred commands exist as Cobra subcommands so help text is accurate from day one and later changes only fill in `RunE`.

## Risks / Trade-offs

- **modernc.org/sqlite performance** is lower than CGO `mattn/go-sqlite3` for very large repos. Acceptable for tier-1; revisit if benchmarks show issues.
- **Tree-sitter Go binding (`smacker/go-tree-sitter`) is CGO**. This conflicts with the CGO-free SQLite choice and forces CGO anyway. Mitigation: accept CGO for the parser, keep SQLite CGO-free so it still works in pure-Go test contexts (parser tests are skipped under `-tags=nosqlite_cgo` if needed). If this is unacceptable we can switch to `tree-sitter/go-tree-sitter` v2 once a pure-Go option exists.
- **Stable IDs depend on `qualifiedName` and signature normalization being deterministic**. Mitigation: parser unit tests assert ID stability across runs and across formatting changes.
- **`rg` shell-out has different ignore semantics than the Go fallback** (rg respects multiple ignore files by default). Mitigation: document the divergence and write tests that run both discoverers on the same fixture and assert the file set is equal.
- **FTS5 BM25 ranking is crude for code**. Acceptable: tier-2 adds vector search; tier-3 adds graph and merging. Tier-1's `query` is documented as "keyword match, no semantic ranking".
- **Schema-only embeddings table**: adding it now without using it might confuse readers. Mitigation: design.md and a `-- TIER 2` comment in the migration explain it.

## Migration Plan

This is a greenfield change. No existing data to migrate. Schema is `migrations/0001_init.sql`; the migration runner applies it on first `index` run and records the version in a `schema_migrations` table.

Rollback: delete the SQLite file and remove the binary. Schema versions are tracked so future destructive migrations can be detected and refused.

## Open Questions

None blocking — all tier-1 decisions are locked. Items below are flagged for tier-2+:

- Will sqlite-vec require switching to CGO SQLite? (Decision in `codekg-vector-embeddings`.)
- How much body normalization is needed for stable signature hashes across formatters? (Decision in `codekg-multi-language-parsers` if Go's gofmt assumption breaks.)
- Should `codekg query` accept `--limit` defaults from config or only flags? (Cosmetic; default to flag-only with config-file override.)
