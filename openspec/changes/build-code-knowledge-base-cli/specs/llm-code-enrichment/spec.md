## ADDED Requirements

### Requirement: Enrichment is explicitly configured

The system SHALL require explicit LLM and embedding provider configuration before sending source-derived content to external APIs.

#### Scenario: Missing provider configuration

- **WHEN** enrichment is requested without provider credentials or endpoint configuration
- **THEN** the system exits with a non-zero status and explains which configuration is missing

### Requirement: Enricher generates code summaries

The system SHALL generate concise summaries for selected code entities using a configured LLM provider.

#### Scenario: Function summary stored

- **WHEN** enrichment processes a parsed function entity
- **THEN** the system stores the generated summary on the entity record

### Requirement: Enricher generates embeddings

The system SHALL generate embeddings for searchable chunks or entities using a configured embedding API.

#### Scenario: Chunk embedding stored

- **WHEN** enrichment processes a code chunk
- **THEN** the system stores the returned embedding vector with that chunk

### Requirement: Enrichment respects privacy filters

The system SHALL apply exclude paths, max file size, test inclusion settings, and any configured privacy filters before sending content to LLM or embedding APIs.

#### Scenario: Excluded file is not sent externally

- **WHEN** a file matches an exclude pattern
- **THEN** no content from that file is sent to an LLM or embedding provider

### Requirement: Enrichment supports dry-run reporting

The system SHALL support a dry-run mode that reports which entities and chunks would be sent to providers without making network calls.

#### Scenario: Dry run avoids network calls

- **WHEN** a user runs enrichment in dry-run mode
- **THEN** the system reports planned request counts and content sources without calling the configured provider
