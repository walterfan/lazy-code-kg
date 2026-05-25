## ADDED Requirements

### Requirement: LLM provider interface

The system SHALL define an `LLMProvider` interface that exposes `Name()`, `Model()`, and `Complete(ctx, LLMRequest) (string, error)`.

#### Scenario: Provider returns text

- **WHEN** `Complete` is called with a valid request
- **THEN** the provider returns the generated text or a wrapped error

### Requirement: OpenAI-compatible LLM provider

The system SHALL ship an OpenAI-compatible chat completion provider that POSTs to `<base_url>/chat/completions` with the configured model, system prompt, user prompt, max tokens, and temperature.

#### Scenario: Configured base URL is used

- **WHEN** the provider is configured with `base_url: https://example.com/v1`
- **THEN** the request URL is `https://example.com/v1/chat/completions`

#### Scenario: Missing API key env var fails fast

- **WHEN** the configured `api_key_env` resolves to an empty string at startup
- **THEN** the CLI exits with a non-zero status before any network call

### Requirement: LLM provider does not log secrets

The system SHALL NOT print API keys or `Authorization` header values at any log level, and SHALL redact them in debug logs of HTTP requests.

#### Scenario: Debug logs scrub Authorization

- **WHEN** the user runs `codekg enrich --debug`
- **THEN** any logged HTTP request shows `Authorization: REDACTED`

### Requirement: LLM provider retries transient failures

The system SHALL retry HTTP 429, 5xx, and network errors up to `max_retries` with exponential backoff and jitter, and SHALL fail fast on 4xx other than 429.

#### Scenario: 429 is retried

- **WHEN** the provider returns HTTP 429
- **THEN** the client retries with backoff up to `max_retries` times before failing
