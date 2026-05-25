## MODIFIED Requirements

### Requirement: Store reserves embedding metadata for tier-2

The system SHALL populate (not just reserve) the `embeddings` table with one row per stored vector, and SHALL create per-`(provider, model)` sqlite-vec virtual tables on demand.

#### Scenario: Embeddings table contains rows after embed

- **WHEN** the user runs `codekg embed` against a populated database
- **THEN** the `embeddings` table contains one row per embedded chunk and the matching virtual table exists
