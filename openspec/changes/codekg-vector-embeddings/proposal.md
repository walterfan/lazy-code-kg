## Why

Tier-1 retrieval is FTS5-only. Keyword match misses paraphrased queries ("where is auth enforced?" vs the literal token `authenticate`). This change adds vector storage via sqlite-vec, an embedding provider abstraction, the indexing path that produces chunk embeddings, and vector retrieval merged with FTS5 results into a hybrid score.

This change is independent of LLM summary enrichment (`codekg-llm-enrichment`), even though both involve external APIs. Embedding API calls go through the same provider boundary so privacy and dry-run rules apply uniformly.

## What Changes

- Add an `EmbeddingProvider` interface with implementations for OpenAI-compatible endpoints (the design.md `text-embedding-3-small` example).
- Add `codekg embed <repo>` subcommand that walks chunks for a repo and generates embeddings, with `--dry-run`, `--model`, and `--limit` flags.
- Add provider config under `config.yaml` `enrichment.embedding.{provider, model, base_url, api_key_env, batch_size, max_retries}`. API keys are referenced by env var name only — never written to config or logs.
- Migrate the schema to extend the tier-1 reserved `embeddings` table with sqlite-vec virtual tables for nearest-neighbor search, keyed by `(provider, model, dimension)`.
- Validate sqlite-vec extension availability at startup; emit an actionable error if missing.
- Implement vector retrieval: on `codekg query <text> --vector`, embed the query, run KNN against the sqlite-vec table, return scored chunks.
- Implement score merging: when both FTS and vector are enabled, merge by reciprocal rank fusion (RRF) and tag results with contributing sources.
- Reject queries when the configured embedding model differs from the model that produced the stored embeddings (no silent dimension/model mixing).

## Capabilities

### New Capabilities

- `codekg-embedding-providers` — Embedding provider interface, OpenAI-compatible implementation, config validation, dry-run reporting, retries.
- `codekg-vector-storage` — sqlite-vec virtual tables, embedding metadata, model/dimension validation, KNN queries.
- `codekg-vector-retrieval` — Query embedding, vector KNN, RRF score merging with FTS, source-tagged results.

### Modified Capabilities

- `local-codekg-storage-foundation` — Modified to load the sqlite-vec extension, populate the `embeddings` table, and add per-`(provider, model)` virtual tables.
- `codekg-keyword-query` — Modified to allow `--vector`, `--no-fulltext`, and `--source` flags that combine sources via RRF.

## Impact

- Affected code: `internal/enricher/embedding/`, `internal/store/vec/`, `internal/retriever/`, `cmd/codekg/embed.go`, `cmd/codekg/query.go`, `migrations/0002_vec.sql`.
- New dependencies: sqlite-vec extension binary or `github.com/asg017/sqlite-vec-go-bindings` (depends on chosen distribution model), an HTTP client (likely `net/http` only — no Resty needed for this slice).
- Network: embedding API calls go to the configured `base_url`. Dry-run mode and exclude-path filters apply.
- Privacy: chunk content is sent to the embedding provider when `embed` is invoked. Dry-run reports counts and sources before any network call. The same `parser.exclude` patterns that control what's parsed also control what's embeddable.
- Storage: the `embeddings` table grows with `O(chunks × models)`. Model switches don't delete old vectors; users can drop them with `codekg embed --prune-model <model>`.
