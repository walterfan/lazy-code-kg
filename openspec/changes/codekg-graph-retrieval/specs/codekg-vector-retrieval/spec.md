## MODIFIED Requirements

### Requirement: Retriever merges sources with RRF

The system SHALL merge results from FTS, vector, and graph retrieval (when each is enabled) using reciprocal rank fusion with `k=60` and weight 1.0 per source by default, and SHALL include each contributing source's rank in the result `Explanation`.

#### Scenario: Three-source merge explains contributions

- **WHEN** a result appears in FTS, vector, and graph results
- **THEN** its `Explanation` lists `fulltext rank=N`, `vector rank=M`, `graph rank=P (distance=D)`, and the merged RRF score
