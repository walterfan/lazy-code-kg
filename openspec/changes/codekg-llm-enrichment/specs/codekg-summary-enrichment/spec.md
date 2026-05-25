## ADDED Requirements

### Requirement: Enrich command summarizes selected entities

The system SHALL provide `codekg enrich [--repo PATH] [--kind LIST] [--limit N] [--dry-run] [--force]` that generates summaries for entities matching the filters and persists them to `entities.summary`.

#### Scenario: Function summary stored

- **WHEN** `codekg enrich --kind function --limit 1` is run against a populated database
- **THEN** the LLM is called once and the resulting summary is written to that function's `entities.summary`

#### Scenario: Dry run avoids network calls

- **WHEN** `codekg enrich --dry-run` is run
- **THEN** stdout contains a report of entities to be summarized, character counts, estimated request count, and the configured provider/model, and no HTTP call is made

### Requirement: Enrichment is idempotent by prompt+content hash

The system SHALL skip entities whose `(owner, provider, model, prompt_hash, content_sha256)` row already exists in the `enrichments` table, unless `--force` is passed.

#### Scenario: Re-run with no changes is a no-op

- **WHEN** `codekg enrich` is run twice with no source changes and the same prompt template
- **THEN** the second run reports zero LLM calls

#### Scenario: --force re-summarizes

- **WHEN** the user runs `codekg enrich --force`
- **THEN** every selected entity is re-summarized regardless of cached rows

### Requirement: Enrichment honors stricter privacy filters

The system SHALL apply `enrichment.privacy.deny_paths` (in addition to `parser.exclude`) before sending content to the LLM provider, with sensible defaults for secrets/keys/.env files.

#### Scenario: Default deny_paths blocks secrets directory

- **WHEN** an entity's file matches the default `**/secrets/**` deny pattern
- **THEN** the enrichment skips that entity and counts it under `denied_by_privacy_filter`

### Requirement: Summaries are FTS-searchable

The system SHALL include `entities.summary` in the `entities_fts` virtual table so summaries are returned by keyword queries.

#### Scenario: Token in summary matches

- **WHEN** an entity's summary contains the query token but its name and signature do not
- **THEN** `codekg query <token>` returns that entity with `source="fulltext"`

### Requirement: Enrichment records provenance

The system SHALL record one row per LLM call in the `enrichments` table containing `(owner_kind, owner_id, provider, model, prompt_hash, content_sha256, summary, created_at)`.

#### Scenario: History is preserved across prompt changes

- **WHEN** the user changes the prompt template and re-runs `codekg enrich`
- **THEN** the `enrichments` table contains both the old and new rows for affected entities, and `entities.summary` reflects the newest one
