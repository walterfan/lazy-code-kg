## Why

Tier-1 and tier-2 produce structural and semantic-vector views of the codebase. Neither tells a human or agent *what a function does* in plain language. This change adds an opt-in `codekg enrich` subcommand that generates short LLM summaries for selected entities and persists them on the entity's `summary` field, where they're already FTS-indexed.

Enrichment is explicitly decoupled from `index`: indexing remains offline-only and deterministic. Users who don't want any source code leaving their machine never trigger an LLM call.

## What Changes

- Add an `LLMProvider` interface with an OpenAI-compatible chat completion implementation that supports configurable system/user prompt templates.
- Add `codekg enrich [--repo PATH] [--kind function,struct,...] [--limit N] [--dry-run]` subcommand.
- Add config block `enrichment.llm.{provider, base_url, model, api_key_env, max_tokens, temperature, system_prompt_path, user_prompt_template, batch_size, max_retries}`.
- Reuse the privacy filter set from `codekg-vector-embeddings`: `parser.exclude`, `parser.max_file_size_kb`, plus an additional `enrichment.privacy.deny_paths` for content that may be parsed locally but never sent to LLM providers.
- Implement dry-run reporting (entities to be summarized, characters per entity, estimated requests).
- Persist summaries to `entities.summary` and update FTS triggers so summaries become searchable.
- Track enrichment provenance in a new `enrichments` table: `(owner_kind, owner_id, provider, model, prompt_hash, content_sha256, created_at)`.

## Capabilities

### New Capabilities

- `codekg-llm-providers` — LLM provider interface, OpenAI-compatible implementation, prompt templating, retries, secret hygiene.
- `codekg-summary-enrichment` — `enrich` subcommand, entity selection, dry-run, persistence, idempotent re-enrichment by content+prompt hash.

### Modified Capabilities

- `codekg-keyword-query` — Modified so summary text contributes to FTS results once present.

## Impact

- Affected code: `internal/enricher/llm/`, `cmd/codekg/enrich.go`, `migrations/0003_enrichments.sql`.
- New dependencies: none beyond what `codekg-vector-embeddings` already adds for HTTP. Prompt templates use `text/template`.
- Network: chat-completion API calls go to the configured `base_url`. Dry-run avoids them.
- Privacy: function bodies and doc strings are sent to the LLM provider. The `enrichment.privacy.deny_paths` gives users a stricter knob than the parser's `exclude_paths`.
- No schema break: tier-1's `entities.summary` column is finally populated. Tier-3's FTS5 triggers already index it.
