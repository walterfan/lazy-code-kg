## ADDED Requirements

### Requirement: Retriever parses query intent

The system SHALL convert a natural-language query into a `QueryIntent` containing the original query, extracted entities, relation hints, keywords, and intent type.

#### Scenario: Impact query intent

- **WHEN** a user asks what depends on a named function
- **THEN** the retriever marks the intent as an impact or trace-style query and extracts the named entity candidate

### Requirement: Retriever combines full-text, vector, and graph sources

The system SHALL retrieve candidates from enabled full-text, vector, and graph sources and merge them into ranked `RetrievalResult` values.

#### Scenario: Hybrid search with all sources enabled

- **WHEN** full-text, vector, and graph retrieval are enabled
- **THEN** the result includes ranked entities, chunks, graph context, total score, and explanation of contributing sources

### Requirement: Retriever supports source toggles

The system SHALL respect search options that enable or disable vector, graph, and full-text retrieval independently.

#### Scenario: Vector disabled

- **WHEN** `EnableVector` is false
- **THEN** retrieval does not execute vector search and does not include vector source scores

### Requirement: Retriever bounds graph expansion

The system SHALL bound graph traversal using the configured maximum hop count.

#### Scenario: Max hops enforced

- **WHEN** `MaxHops` is set to one
- **THEN** graph expansion includes only direct neighbors from seed entities

### Requirement: Retriever filters low-relevance results

The system SHALL filter merged results below the configured relevance threshold.

#### Scenario: Low score omitted

- **WHEN** a candidate's merged score is below `RelevanceThreshold`
- **THEN** the candidate is omitted from the final retrieval result
