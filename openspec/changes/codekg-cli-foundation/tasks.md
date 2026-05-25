## 1. CLI Foundation

- [x] 1.1 Add Cobra and Viper dependencies; create root command in `cmd/codekg/main.go` with `--version`, `--help`, `--config`, `--db` flags.
- [x] 1.2 Implement layered config loader (file → env `CODEKG_*` → flags) with defaults and an `XDG_CACHE_HOME` resolver for the default DB path.
- [x] 1.3 Register subcommand skeletons: `index`, `query`, `graph`, `repo list|show|remove`, `mcp`. Deferred commands return a "not yet implemented; tracked by <change-id>" error.
- [x] 1.4 Add command-level tests using Cobra's in-memory exec for `--version`, `--help`, missing required args, invalid `--db` path, and "not yet implemented" exits.

## 2. Storage Schema

- [x] 2.1 Add `modernc.org/sqlite` and pick a migration runner (e.g., embed `migrations/*.sql` and apply in order, recording in `schema_migrations`).
- [x] 2.2 Write `migrations/0001_init.sql` with all tables from design (`repositories`, `files`, `entities`, `relations`, `chunks`, FTS5 virtual tables, FTS triggers, reserved `embeddings` table).
- [x] 2.3 Implement `internal/store` interfaces: `RepoStore`, `EntityStore`, `RelationStore`, `ChunkStore`, `FileSyncStore`, `KeywordSearchStore`. Each takes `context.Context` and returns wrapped errors.
- [x] 2.4 Implement transactional batch writes per file change so relations never reference missing entities.
- [x] 2.5 Add storage tests: migration idempotency, transaction rollback on FK violation, FTS5 sync via triggers, file-sync delete cascade.

## 3. Repository Parsing (Go only)

- [x] 3.1 Add `smacker/go-tree-sitter` and the Go grammar; create `internal/parser/treesitter` package.
- [x] 3.2 Implement Go entity extraction: package, file, function, method, struct, interface, variable, constant. Populate `signature`, `doc_string`, and (when `IncludeBody`) `body`.
- [x] 3.3 Implement stable ID computation per the design's hash scheme; assert determinism with a unit test.
- [x] 3.4 Emit `CONTAINS` relations (file → entity) and `IMPORTS` relations (file → synthetic package entity).
- [x] 3.5 Add parser tests using small fixture files in `internal/parser/treesitter/testdata/`: a function, a method on a pointer receiver, a struct with a doc comment, an interface, an import block.
- [x] 3.6 Add an ID-stability test: parse the same fixture twice and assert all IDs match.

## 4. File Discovery

- [x] 4.1 Define `Discoverer` interface in `internal/syncer`.
- [x] 4.2 Implement `RipgrepDiscoverer` that shells out to `rg --files --null --hidden --no-messages` with extension filters.
- [x] 4.3 Implement `WalkDiscoverer` using `filepath.WalkDir` + `sabhiram/go-gitignore` + `bmatcuk/doublestar/v4` for excludes.
- [x] 4.4 Add a `Detect()` constructor that returns `RipgrepDiscoverer` when `rg --version` succeeds, else `WalkDiscoverer`.
- [x] 4.5 Add a parity test: both discoverers produce the same set of relative paths for the parser fixtures.

## 5. Indexing Workflow

- [x] 5.1 Implement `internal/syncer/IndexService` that orchestrates discovery → file-hash diff → parse → transactional persist → orphan cleanup.
- [x] 5.2 Implement file-hash diff: read `files` table, walk discovered files, classify into `added | changed | unchanged | removed`.
- [x] 5.3 Implement orphan cleanup: delete `files` rows for `removed` and `changed` (cascades remove entities/relations/chunks).
- [x] 5.4 Implement progress reporting: print per-100-file progress to stderr; print final summary line to stdout in a stable format.
- [x] 5.5 Wire `codekg index <path>` to `IndexService`. Validate path, derive repo ID, resolve DB path, run.
- [x] 5.6 Add end-to-end test: index a fixture repo into a temp DB, assert counts, change one file, re-index, assert incremental counts.

## 6. Keyword Query

- [x] 6.1 Implement `internal/retriever/FTSRetriever` that runs an FTS5 `MATCH` query against `entities_fts` and returns scored, source-tagged results.
- [x] 6.2 Wire `codekg query <text> [--limit N] [--db PATH]` to the retriever; render results as a table or JSON (`--json`).
- [x] 6.3 Reject use against a missing DB or unmigrated DB with an actionable error.
- [x] 6.4 Add retriever tests: token in signature, token in doc string, no matches, `--limit` enforcement.

## 7. Documentation and Verification

- [x] 7.1 Update `README.md`: replace "Planned CLI shape" examples for `index` and `query` with verified usage; keep deferred commands flagged.
- [x] 7.2 Update `AGENTS.md`: add `go build ./cmd/codekg`, `go test ./...`, `codekg index <path>`, `codekg query <text>` to the commands table.
- [x] 7.3 Add `config/codekg.example.yaml` with all knobs (database, parser, enrichment.llm, enrichment.embedding) and inline comments noting which keys are honored in tier-1.
- [x] 7.4 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, and `go build ./...`. Capture results in the PR description.
- [x] 7.5 Run `openspec status --change codekg-cli-foundation` and confirm apply-ready.
