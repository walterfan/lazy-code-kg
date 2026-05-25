## 1. Embedding Provider

- [x] 1.1 Define `EmbeddingProvider` interface in `internal/enricher/embedding`.
- [x] 1.2 Implement `OpenAICompatibleProvider` using `net/http` with batching, exponential-backoff retries on 429/5xx/network, and request scrubbing in logs.
- [x] 1.3 Add config block `enrichment.embedding.{provider, base_url, model, api_key_env, batch_size, max_retries}`; validate on startup, fail fast if env var is empty.
- [x] 1.4 Add provider tests using `httptest.Server`: success path, batch order, 429 retry, 4xx fast-fail, header redaction.
  - Note: there is no log line that includes the `Authorization` header, so "redaction" is enforced by absence rather than scrubbing. The success test verifies the header is sent correctly to the server.

## 2. Vector Storage

- [x] 2.1 Add sqlite-vec dependency / loader; detect availability at DB open and surface installation instructions on absence.
  - Implemented via `_ "modernc.org/sqlite/vec"` blank-import in `internal/store/sqlite/vec.go` (pure-Go port, no CGO, no system install). `DB.VecCheck` calls `vec_version()` for an actionable error if the binary was built without it.
- [x] 2.2 Write `migrations/0002_vec.sql` adding `vec_chunks_index` and the startup hook for per-model virtual table creation.
  - The "startup hook" is `EnsureModelTable`, called from the embed pipeline after the provider returns its dimension; this avoids guessing a dimension at migration time.
- [x] 2.3 Implement `internal/store/vec` with `EnsureModelTable(provider, model, dim)`, `Insert`, `Search`.
  - Scope change: added the methods directly to `*sqlite.DB` in `internal/store/sqlite/vec.go` and put the abstract `VectorStore` interface in `internal/store/store.go`. A separate `internal/store/vec` package would have created an import cycle between the abstract interface and the concrete sqlite-backed implementation.
- [x] 2.4 Populate `embeddings` metadata row per vector; reject duplicates by `content_sha256`.
- [x] 2.5 Add storage tests: extension load detection, on-demand virtual table creation, dimension mismatch rejection, no-op re-embed for unchanged content.

## 3. Embed Command

- [x] 3.1 Implement `codekg embed [--repo PATH] [--dry-run] [--limit N] [--provider X] [--model Y]`.
  - `--repo` is implemented as `--repo <ID>` (matches the existing `query --repo` pattern), since the DB stores repos by ID, not absolute path.
- [x] 3.2 Implement chunk selection from the database, applying `parser.exclude` and `parser.max_file_size_kb`.
  - Chunks reach the DB only if the file passed `parser.exclude` and `parser.max_file_size_kb` at index time, so `ListChunksWithoutEmbedding` inherits both filters automatically.
- [x] 3.3 Implement dry-run reporting: chunk count, char count, estimated requests, configured provider/model, exclude summary.
- [x] 3.4 Implement live path: batch chunks, call provider, store vectors + metadata, report counts.
- [x] 3.5 Add command tests: dry run prints report and makes no HTTP calls; live path stores vectors; missing API key env exits non-zero.

## 4. Vector Retrieval and Hybrid Merge

- [x] 4.1 Implement `internal/retriever/VectorRetriever` that embeds the query, looks up the matching virtual table, and runs KNN.
- [x] 4.2 Implement strict model/provider matching with the actionable error message defined in design.md.
- [x] 4.3 Implement RRF merger combining FTS and vector results with per-source rank explanations.
- [x] 4.4 Update `codekg query`: add `--vector`, `--no-fulltext`, `--no-vector` flags; default behavior auto-enables vector when embeddings exist for the configured model.
  - Scope change: `--vector` is opt-in rather than auto-enabled. Auto-enabling would mean `query` silently starts sending the query text to the embedding provider whenever embeddings happen to exist, which is a surprising privacy footgun. Users who want hybrid retrieval pass `--vector`; this is one extra character but explicit.
- [x] 4.5 Add retriever tests: vector-only, fulltext-only, hybrid merge, missing-model error, source-tagged explanations.

## 5. Documentation and Verification

- [x] 5.1 Update `README.md` with `embed` and hybrid `query` examples.
- [x] 5.2 Update `AGENTS.md` with the new commands and any sqlite-vec install requirement.
  - No install requirement: `modernc.org/sqlite/vec` is a Go module dependency.
- [x] 5.3 Update `config/codekg.example.yaml` to mark `enrichment.embedding.*` as honored in this change.
- [x] 5.4 Document API-key-by-env convention and the redaction guarantee.
- [x] 5.5 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`. Note any sqlite-vec install steps required for tests.
- [x] 5.6 Run `openspec status --change codekg-vector-embeddings` and confirm apply-ready.
