## MODIFIED Requirements

### Requirement: Query command returns FTS5 keyword matches

The system SHALL accept a free-text query string and return ranked entity matches from the FTS5 index, where the index covers `name`, `qualified_name`, `signature`, `doc_string`, and `summary`. When summaries are populated by `codekg enrich`, they SHALL be included in match scoring.

#### Scenario: Token only in summary still matches

- **WHEN** an entity's summary text contains the query token, but its name, qualified name, signature, and doc string do not
- **THEN** the query command returns that entity with `source="fulltext"`
