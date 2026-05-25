## ADDED Requirements

### Requirement: Embedding provider interface

The system SHALL define an `EmbeddingProvider` interface that exposes `Name()`, `Model()`, `Dimension()`, and `Embed(ctx, batch) ([][]float32, error)`.

#### Scenario: Provider returns vectors in input order

- **WHEN** `Embed` is called with `["a", "b", "c"]`
- **THEN** the returned slice has length 3 and `result[i]` corresponds to `batch[i]`

### Requirement: OpenAI-compatible embedding provider

The system SHALL ship an OpenAI-compatible embedding provider that POSTs to `<base_url>/embeddings` with the configured model and an `Authorization: Bearer <env-var-value>` header.

#### Scenario: Configured base URL is used

- **WHEN** the provider is configured with `base_url: https://example.com/v1`
- **THEN** the request URL is `https://example.com/v1/embeddings`

#### Scenario: Missing API key env var fails fast

- **WHEN** the configured `api_key_env` resolves to an empty string at startup
- **THEN** the CLI exits with a non-zero status and prints which env var is missing, before any network call

### Requirement: Embed command supports dry-run

The system SHALL provide `codekg embed --dry-run` that reports the chunks that would be embedded, applies privacy filters, and exits without making network calls.

#### Scenario: Dry run prints counts only

- **WHEN** `codekg embed --dry-run` is run
- **THEN** stdout contains a report with chunk count, character count, estimated request count, and the configured provider/model, and no HTTP request is made

### Requirement: Embedding does not log secrets

The system SHALL NOT print API keys, raw `Authorization` headers, or full request bodies (when they include credentials) at any log level.

#### Scenario: Debug logs scrub Authorization

- **WHEN** the user runs `codekg embed --debug`
- **THEN** any logged HTTP request shows `Authorization: REDACTED` and never the bearer token

### Requirement: Embedding retries transient failures

The system SHALL retry transient embedding failures (HTTP 429, 5xx, network errors) up to `max_retries` times with exponential backoff and jitter, and SHALL fail fast on 4xx other than 429.

#### Scenario: 429 is retried

- **WHEN** the provider returns HTTP 429
- **THEN** the client retries with backoff up to `max_retries` times before failing
