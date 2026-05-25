## Context

Earlier proposals coupled LLM enrichment to indexing. This change separates them so the default `codekg index` path remains a deterministic, offline operation. Enrichment is a deliberate user action with its own command, config block, and dry-run.

## Goals / Non-Goals

**Goals:**

- `codekg enrich` is opt-in, with a default `--dry-run` recommendation in help text.
- Idempotent: re-running `enrich` does not re-summarize unchanged entities with the same prompt.
- Privacy filters are stricter than indexing filters (denylist is additive).
- Prompt template is user-configurable via a file path or inline string.
- Summaries become searchable through the existing FTS surface.

**Non-Goals:**

- Generating embeddings from summaries (handled by `codekg-vector-embeddings`; users can re-run `embed` after `enrich` to embed the new summary text).
- Multi-turn agentic enrichment; one prompt → one summary.
- Streaming output; we collect the full response before persisting.

## Decisions

### Provider interface

```go
type LLMProvider interface {
    Name() string
    Model() string
    Complete(ctx context.Context, req LLMRequest) (string, error)
}

type LLMRequest struct {
    SystemPrompt string
    UserPrompt   string
    MaxTokens    int
    Temperature  float64
}
```

Chat-style providers map system/user to roles. Completion-style providers concatenate. The interface stays simple so tests with fakes are trivial.

### Idempotency via prompt + content hash

`enrichments` table:

```sql
CREATE TABLE enrichments (
  owner_kind TEXT NOT NULL,
  owner_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  prompt_hash TEXT NOT NULL,    -- sha256(rendered system+user prompt template)
  content_sha256 TEXT NOT NULL, -- sha256 of the entity body+signature+doc submitted
  summary TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (owner_kind, owner_id, provider, model, prompt_hash)
);
```

Re-enrich path:

1. Compute `content_sha256` and `prompt_hash`.
2. If a row exists for this `(owner, provider, model, prompt_hash)` and `content_sha256` matches, skip.
3. Otherwise call the LLM, insert a row, and update `entities.summary` to the latest summary for the row's owner.

`entities.summary` always reflects the most recent enrichment per entity. The `enrichments` table preserves history across prompt or model changes.

### Prompt template

Default system prompt (configurable):

```
You are a code summarizer. Produce a 1-2 sentence summary describing what this code does, focused on intent. Do not invent behavior. Do not include code in the response.
```

Default user prompt template (Go template):

```
Language: {{.Language}}
Kind: {{.Kind}}
Qualified name: {{.QualifiedName}}
Signature: {{.Signature}}
Doc: {{.DocString}}
Body:
{{.Body}}
```

Users can override via `system_prompt_path` (file) or `user_prompt_template` (inline). The rendered prompt is hashed for idempotency.

### Privacy

Two layers:

- `parser.exclude` — applies during indexing; controls what's *parseable*.
- `enrichment.privacy.deny_paths` — applies during enrichment; controls what may be *sent*. Defaults to `["**/secrets/**", "**/*.pem", "**/*.key", "**/.env*"]`.

Both apply additively. Dry-run reports which entities would be excluded by either filter.

### Retries and rate limits

Same backoff strategy as `codekg-vector-embeddings`: retry 429/5xx/network up to `max_retries` with exponential backoff and jitter. Fail fast on 4xx (except 429). Errors per entity are non-fatal: the summary is left unchanged and the failure is counted in the summary report.

## Risks / Trade-offs

- **Prompt drift over time.** Hashing the rendered prompt means template tweaks invalidate cached summaries. Acceptable: cost of regeneration is bounded by `--limit` and the user's batch decision.
- **LLM hallucination.** Mitigation: prompt restricts invention; we don't merge LLM output into structural fields, only into `summary`.
- **Cost.** Mitigation: dry-run, `--limit`, `--kind` filter, idempotent skip.
- **Coupling to provider quirks** (e.g., OpenAI vs Azure routing). Mitigation: keep the interface tiny; one OpenAI-compatible implementation handles both via `base_url`.

## Migration Plan

Additive `migrations/0003_enrichments.sql`. No tier-1/tier-2 data is touched. Rollback: drop the `enrichments` table; clear `entities.summary` if desired.

## Open Questions

- Should we add a `--force` flag to bypass the idempotency check? Default yes; useful for prompt iteration.
- Should we batch multiple entity prompts into a single LLM request to save round-trips? Default no for tier-3; revisit if cost becomes an issue.
