## Context

The project already has the main building blocks for an answer command:

- `codekg query` performs GraphRAG-style retrieval by combining keyword, available vector, and graph results through RRF.
- `internal/enricher/llm` provides an OpenAI-compatible chat-completion provider.
- Indexed entities already contain names, qualified names, paths, line ranges, signatures, doc strings, summaries, and optional bodies.

The missing piece is a CLI surface that turns retrieved context into an answer and cites the source entity.

## Goals / Non-Goals

**Goals:**

- Provide `codekg agent <question>` that returns a concise natural-language answer.
- Reuse the existing retrieval behavior instead of forking ranking logic.
- Include citations in the answer prompt and in structured JSON output.
- Make the privacy boundary clear: `agent` may send retrieved context to the configured LLM provider.
- Keep tests deterministic with fake LLM and embedding providers.

**Non-Goals:**

- Interactive multi-turn chat.
- Tool-calling/agent loops.
- Streaming output.
- New LLM provider types.
- Persisting agent answers.

## Decisions

### Shared retrieval helper

Refactor the retrieval body in `cmd/codekg/cli/query.go` into a helper that returns:

- final RRF results
- per-source keyword/vector/graph results
- warnings from optional source failures

`query` keeps formatting retrieved rows. `agent` uses the same helper to build context.

### Agent prompt

`agent` builds a bounded context from the top retrieved entities:

- kind
- qualified name
- file path and line range
- signature
- doc string
- summary
- bounded body snippet

The system prompt tells the model to answer only from context, cite file/line ranges, and say when context is insufficient. This is intentionally not a free-form repo-wide LLM ask.

### Output modes

Default output is the answer text only. `--show-context` appends the retrieved context list for debugging. `--json` emits:

```json
{
  "answer": "...",
  "citations": ["cmd/codekg/main.go:16-21"],
  "context": [...]
}
```

### LLM configuration

`agent` uses the same `enrichment.llm.*` fields and shorthand `.env` variables as `enrich`. For `openai-compatible`, missing `LLM_API_KEY`, model, or base URL fails before any network call. For `codex-cli`, `agent` invokes `codex exec` with the prompt on stdin and does not require an API key or base URL.

## Risks / Trade-offs

- LLM output can hallucinate. Mitigation: strict prompt, bounded context, citations, and JSON/debug context.
- Context can include source body text. Mitigation: explicit docs; no automatic calls from `query`; only `agent` sends context.
- Refactoring query risks changing output. Mitigation: keep existing query tests and add agent-specific tests around the shared helper.

## Migration Plan

No schema migration is required. Existing databases work as long as they have indexed entities. Better answers require embeddings (`codekg embed`) and graph edges (`codekg index --resolve`), but `agent` can still use keyword-only context if optional sources are unavailable.
