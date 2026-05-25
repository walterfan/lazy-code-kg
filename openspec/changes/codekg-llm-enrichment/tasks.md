## 1. LLM Provider

- [x] 1.1 Define `LLMProvider` and `LLMRequest` in `internal/enricher/llm`.
- [x] 1.2 Implement `OpenAICompatibleProvider` (chat completions) with retries, header scrubbing, configurable timeouts.
- [x] 1.3 Add config block `enrichment.llm.{provider, base_url, model, api_key_env, max_tokens, temperature, system_prompt_path, user_prompt_template, batch_size, max_retries}`.
- [x] 1.4 Add provider tests using `httptest.Server`: success, 429 retry, 4xx fail-fast, header redaction.

## 2. Schema and Persistence

- [x] 2.1 Write `migrations/0003_enrichments.sql` adding the `enrichments` table and its indices.
- [x] 2.2 Implement `EnrichmentStore` interface: `Get(owner, provider, model, prompt_hash)`, `Insert`, `LatestSummary(owner) string`.
- [x] 2.3 Add a transaction that inserts an `enrichments` row and updates `entities.summary` atomically.
- [x] 2.4 Add storage tests: idempotent insert, history preservation across prompt changes, summary update.

## 3. Prompt Templating

- [x] 3.1 Implement default system prompt and Go template for the user prompt.
- [x] 3.2 Implement template loading from file (`system_prompt_path`) or inline string (`user_prompt_template`).
- [x] 3.3 Hash the rendered prompt deterministically (`sha256(system + "\x00" + user)[:16]`).
- [x] 3.4 Add template tests: variable substitution, missing fields, hash stability.

## 4. Enrich Command

- [x] 4.1 Implement `codekg enrich [--repo PATH] [--kind LIST] [--limit N] [--dry-run] [--force]`.
- [x] 4.2 Implement entity selection: by repo, by kind filter, by `--limit`.
- [x] 4.3 Apply `parser.exclude` and `enrichment.privacy.deny_paths` filters; count denied entities separately.
- [x] 4.4 Implement dry-run report: entities, char counts, estimated requests, denied counts, configured provider/model.
- [x] 4.5 Implement live path: idempotent skip, batch through provider, persist atomically, report counts and errors.
- [x] 4.6 Add command tests using a fake provider: dry-run, idempotent skip, `--force`, denied filter, error path.

## 5. FTS Integration

- [x] 5.1 Verify `entities_fts` already includes `summary` (it does in tier-1); add a trigger test that updates fire when `summary` changes.
- [x] 5.2 Add a query test: token only in summary still matches via `codekg query`.

## 6. Documentation and Verification

- [x] 6.1 Update `README.md` with `enrich` examples and the privacy guarantee that `index` is offline.
- [x] 6.2 Update `AGENTS.md` with the `enrich` command and any LLM env requirements.
- [x] 6.3 Update `config/codekg.example.yaml` to mark `enrichment.llm.*` as honored, with a default `enrichment.privacy.deny_paths`.
- [x] 6.4 Document prompt template variables and the prompt-hash idempotency guarantee.
- [x] 6.5 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`.
- [x] 6.6 Run `openspec status --change codekg-llm-enrichment` and confirm apply-ready.
