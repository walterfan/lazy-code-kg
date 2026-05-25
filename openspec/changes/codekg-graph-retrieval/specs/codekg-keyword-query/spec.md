## MODIFIED Requirements

### Requirement: Query command returns FTS5 keyword matches

The system SHALL accept a free-text query string and return ranked entity matches from FTS5, optionally combined with vector and graph retrieval via RRF when those sources are enabled. When `--graph` is set or `--max-hops > 0`, the system SHALL use top FTS/vector hits as graph seeds.

#### Scenario: Graph expansion adds neighbors to results

- **WHEN** `codekg query "auth" --graph --max-hops 1` is run
- **THEN** the result list includes the top FTS/vector hits and their direct neighbors, each tagged by the contributing sources
