## 1. OpenSpec

- [x] 1.1 Create `codekg-agent-answer` proposal, design, specs, and tasks.

## 2. Shared Retrieval

- [x] 2.1 Extract the GraphRAG retrieval body from `cmd/codekg/cli/query.go` into a reusable helper.
- [x] 2.2 Keep existing `query` output and JSON/verbose behavior unchanged through tests.

## 3. Agent Command

- [x] 3.1 Implement `codekg agent <question>` with `--limit`, `--repo`, `--repo-path`, `--max-hops`, `--rel`, `--direction`, `--show-context`, and `--json`.
- [x] 3.2 Build bounded LLM context from retrieved entities and call the existing `internal/enricher/llm` provider.
- [x] 3.3 Return a concise answer by default and structured `{answer,citations,context}` JSON with `--json`.

## 4. Tests

- [x] 4.1 Add fake-provider CLI test for answer generation from retrieved context.
- [x] 4.2 Add tests for citations/JSON, missing LLM config, and `--show-context`.
- [x] 4.3 Add regression coverage that `query` remains retrieval output, not answer output.
- [x] 4.4 Add coverage for `agent --verbose` printing the LLM request and response without API keys.
- [x] 4.5 Add coverage for `codex-cli` provider execution and agent config integration.

## 5. Documentation and Verification

- [x] 5.1 Update `README.md` with `codekg agent` examples and privacy notes.
- [x] 5.2 Update `AGENTS.md` with the `agent` command and LLM requirements.
- [x] 5.3 Document `codex-cli` provider config and behavior.
- [x] 5.4 Run `go fmt ./...`, `go test ./...`, `go build -buildvcs=false -o codekg ./cmd/codekg`.
- [x] 5.5 Run `openspec status --change codekg-agent-answer` and confirm apply-ready.
