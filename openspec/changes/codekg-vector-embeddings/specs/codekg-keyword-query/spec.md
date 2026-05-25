## MODIFIED Requirements

### Requirement: Query command returns FTS5 keyword matches

The system SHALL accept a free-text query string and return ranked entity matches from the FTS5 index when full-text retrieval is enabled, and SHALL combine FTS5 results with vector results via RRF when both sources are enabled.

#### Scenario: Default query enables both sources when embeddings exist

- **WHEN** `codekg query foo` is run against a database that has embeddings for the configured model
- **THEN** the CLI returns merged FTS + vector results tagged by source

#### Scenario: Default query falls back to FTS when no embeddings exist

- **WHEN** `codekg query foo` is run against a database with no embeddings for the configured model
- **THEN** the CLI returns FTS-only results without erroring
