## Context

Tier-1 reserved an `embeddings` metadata table but did not use it. This change activates that table, adds a sqlite-vec-backed virtual table per `(provider, model, dimension)` triple, and wires the retrieval and CLI surface.

## Goals / Non-Goals

**Goals:**

- Single `EmbeddingProvider` interface usable from `embed` and `query` paths.
- Strict model/dimension separation in storage so old embeddings remain valid when a user adds a new model.
- Hybrid retrieval that explains its sources (RRF: which sources contributed at what rank).
- Dry-run path that never makes network calls.
- Config-by-env-name for API keys (no secrets in YAML or logs).

**Non-Goals:**

- LLM summary generation (handled in `codekg-llm-enrichment`).
- Cross-language embedding (e.g., embedding multilingual text differently). Defer.
- Custom tokenizers beyond what the provider does. Defer.
- Reranking with a cross-encoder. Defer.

## Decisions

### Provider interface

```go
type EmbeddingProvider interface {
    Name() string                    // "openai-compatible"
    Model() string                   // "text-embedding-3-small"
    Dimension() int                  // 1536
    Embed(ctx context.Context, batch []string) ([][]float32, error)
}
```

`Embed` accepts a batch and returns vectors in the same order. Batching, retries, and rate-limit backoff live inside the provider implementation. The caller passes whole chunk content; the provider returns `[]float32` for storage compactness (sqlite-vec uses float32).

### sqlite-vec table layout

One vec virtual table per `(provider, model)` pair, named deterministically:

```sql
-- Created on demand by codekg embed when a new (provider, model) appears.
CREATE VIRTUAL TABLE vec_chunks_<provider_slug>_<model_slug> USING vec0(
  embedding float[<dimension>]
);
```

Metadata stays in the tier-1 `embeddings` table. The `owner_id` (chunk ID) is stored alongside the vector via the rowid mapping. We add a join table:

```sql
CREATE TABLE vec_chunks_index (
  vec_table TEXT NOT NULL,
  rowid INTEGER NOT NULL,
  chunk_id TEXT NOT NULL,
  PRIMARY KEY (vec_table, rowid)
);
CREATE INDEX idx_vec_chunks_chunk ON vec_chunks_index(chunk_id);
```

Alternative considered: one big virtual table with `provider_slug` and `model_slug` columns. Rejected because sqlite-vec virtual tables are dimension-specific and mixing dimensions is unsupported.

### Hybrid score merging via Reciprocal Rank Fusion

Given results from FTS and vector:

```
score(d) = sum over sources s of weight_s / (k + rank_s(d))
default k = 60, default weights = 1.0
```

RRF is parameter-light, robust to score scale differences, and easy to explain. The `Explanation` field of `RetrievalResult` lists each source's contributing rank.

Alternative considered: linear weighted sum of normalized scores. Rejected because BM25 and cosine don't normalize to comparable scales without per-corpus calibration.

### Model/dimension safety

Every query that uses vectors must specify (or default from config to) a `(provider, model)`. The retriever:

1. Looks up the matching `vec_chunks_<provider>_<model>` table.
2. If absent, returns an actionable error: "No embeddings exist for provider X model Y. Run `codekg embed --provider X --model Y` first."
3. Never silently falls back to a different model.

### Dry-run reporting

`codekg embed --dry-run` walks the same chunks the live path would, applies privacy filters, computes total characters and estimated request count and tokens (if the provider exposes a tokenizer; otherwise a `chars/4` heuristic). It writes a JSON or table report to stdout and exits 0 without any network call.

### API key handling

Config:

```yaml
enrichment:
  embedding:
    provider: openai-compatible
    base_url: https://api.example.com/v1
    model: text-embedding-3-small
    api_key_env: CODEKG_EMBEDDING_API_KEY
    batch_size: 64
    max_retries: 3
```

The CLI reads `os.Getenv(api_key_env)` at runtime. Logs scrub headers; debug logs of request bodies are gated behind `--debug` and explicitly redact `Authorization`.

## Risks / Trade-offs

- **sqlite-vec distribution.** It's a SQLite extension, not pure Go. We may need to ship a precompiled `.so/.dylib/.dll` per platform or instruct users to `brew install sqlite-vec`. Mitigation: detect at startup, document install paths, fail with an actionable error.
- **Embedding cost.** Indexing a large repo can be expensive. Mitigation: `--limit`, dry-run, exclude paths, and per-chunk `content_sha256` so we never re-embed unchanged content.
- **RRF can hide a strong single-source winner.** Acceptable for now; tier-3 graph retrieval can override with explicit boosts.
- **CGO requirement** (sqlite-vec is a C extension) may force CGO across the whole binary. Mitigation: sqlite-vec is loaded dynamically via SQLite's `LoadExtension`, not linked statically; this should work with both `modernc.org/sqlite` and `mattn/go-sqlite3`. Validate at design implementation time; if not, switch SQLite driver and document the change.

## Migration Plan

`migrations/0002_vec.sql` adds `vec_chunks_index` and a startup hook that loads sqlite-vec and creates per-model virtual tables on demand. No tier-1 data is touched. Rollback: dropping the new tables is safe; tier-1 data remains intact and `query` falls back to FTS-only.

## Open Questions

- Should we support multiple providers active at once (e.g., compare results)? Default: yes — storage already keys by `(provider, model)`, but `query` accepts only one at a time.
- Should chunking strategy change for embeddings vs FTS? Default: same chunks for both, with a future flag to override if recall suffers.
