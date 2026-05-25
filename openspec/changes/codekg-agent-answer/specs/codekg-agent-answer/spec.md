## ADDED Requirements

### Requirement: Agent command answers from retrieved code context

The system SHALL provide `codekg agent <question>` that retrieves relevant code context using the same GraphRAG-style retrieval behavior as `codekg query` and sends a bounded prompt to the configured LLM provider to produce a natural-language answer.

#### Scenario: Entry point answer

- **WHEN** `codekg agent "what's the entry point"` is run against an indexed CLI repository
- **THEN** the command returns a sentence identifying `func main()` and its file/line range when that entity is present in the retrieved context

### Requirement: Agent command cites sources

The system SHALL include source file and line range citations in the prompt and expose citations in JSON output.

#### Scenario: JSON output includes citations

- **WHEN** `codekg agent "what's the entry point" --json` is run
- **THEN** stdout is a JSON object containing `answer`, `citations`, and `context`

### Requirement: Agent command can show retrieved context

The system SHALL support `--show-context` to append the selected retrieved entities used as LLM context.

#### Scenario: Context is displayed

- **WHEN** `codekg agent "what's the entry point" --show-context` is run
- **THEN** stdout includes the answer and a `CONTEXT` section with entity names and file/line ranges

### Requirement: Agent command can show the LLM exchange

The system SHALL support `--verbose` to print the LLM request prompt and the LLM response for debugging answer generation.

#### Scenario: LLM request and response are displayed

- **WHEN** `codekg agent "what's the flow of graph query" --verbose` is run
- **THEN** stdout includes an `LLM REQUEST` section with system and user prompts and an `LLM RESPONSE` section with the provider output
- **AND** stdout does not include API keys

### Requirement: Agent command fails fast without LLM configuration

The system SHALL fail before network calls when the LLM provider cannot be configured from `enrichment.llm.*` or the corresponding environment variables.

#### Scenario: Missing LLM key

- **WHEN** `LLM_API_KEY` is unset and no alternate `api_key_env` resolves to a value
- **THEN** `codekg agent <question>` exits non-zero with an actionable error

### Requirement: Agent command supports Codex CLI as an LLM provider

The system SHALL support `enrichment.llm.provider=codex-cli` as an explicit LLM provider that invokes the Codex command-line tool instead of requiring an OpenAI-compatible HTTP endpoint.

#### Scenario: Codex CLI provider runs without LLM API key

- **WHEN** `codekg agent "what's the entry point"` is run with `enrichment.llm.provider=codex-cli`
- **THEN** the command invokes `codex exec` with the answer prompt on stdin
- **AND** the command does not require `LLM_API_KEY`

### Requirement: Query retrieval behavior is preserved

The system SHALL preserve `codekg query` output behavior while sharing retrieval implementation with `codekg agent`.

#### Scenario: Query still returns rows

- **WHEN** `codekg query "Authenticate"` is run
- **THEN** stdout remains a ranked list of entities rather than an LLM answer
