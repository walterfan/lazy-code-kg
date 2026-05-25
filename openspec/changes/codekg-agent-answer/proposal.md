## Why

`codekg query` now retrieves relevant code with keyword, vector, and graph sources, but users still have to interpret ranked rows themselves. `codekg agent` adds a concise answer layer so a question like "what's the entry point" can return a direct answer with citations.

## What Changes

- Add `codekg agent <question>` as an opt-in LLM-backed command that answers questions from retrieved code context.
- Reuse the existing GraphRAG-style retrieval pipeline from `codekg query`: keyword + available vector + graph expansion, merged with RRF.
- Reuse the existing OpenAI-compatible LLM provider and `enrichment.llm.*` configuration.
- Add answer output with file/line citations, optional `--show-context`, and JSON output.
- Add explicit `codex-cli` LLM provider support for local `codex exec` usage when no HTTP LLM API is reachable.
- Preserve `codekg query` as the retrieval/debug surface.

## Capabilities

### New Capabilities

- `codekg-agent-answer`: Natural-language answer generation over retrieved code context with citations.

### Modified Capabilities

- `codekg-keyword-query`: Shared implementation extracts the existing retrieval behavior into a helper used by both `query` and `agent`; externally visible query behavior remains unchanged.

## Impact

- Affected code: `cmd/codekg/cli/query.go`, new `cmd/codekg/cli/agent.go`, CLI tests, README, AGENTS.
- Uses existing LLM provider code in `internal/enricher/llm`; no new dependencies.
- Network/provider boundary: `codekg agent` sends retrieved indexed context to the configured LLM provider. With `openai-compatible` that is an HTTP endpoint; with `codex-cli` that is the local Codex CLI. `codekg query` remains local retrieval.
- Privacy: command docs must state that `agent` sends selected snippets/signatures/docs/summaries to the provider, unlike `query`.
