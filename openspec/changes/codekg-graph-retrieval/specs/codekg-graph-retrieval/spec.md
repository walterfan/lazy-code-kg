## ADDED Requirements

### Requirement: Graph retriever expands seed entities by bounded hops

The system SHALL traverse the `relations` table from each seed entity up to a configurable `maxHops` (default 2) and SHALL respect an optional `relationTypes` filter and `direction` (`outgoing | incoming | both`, default `both`).

#### Scenario: Max hops enforced

- **WHEN** `maxHops=1` is set with a single seed
- **THEN** the result includes only the seed and its direct neighbors

#### Scenario: Relation type filter

- **WHEN** `relationTypes=["CALLS"]` is set
- **THEN** the result includes only entities reachable through `CALLS` edges

### Requirement: Graph results carry hop-distance scores and explanations

The system SHALL score graph-derived results as `1.0 / (1 + distance)` and SHALL include the seed entity, hop distance, and traversed edge types in the result `Explanation`.

#### Scenario: Distance affects score

- **WHEN** entity A is one hop from the seed and entity B is two hops
- **THEN** A's graph score is greater than B's

### Requirement: Graph retriever participates in RRF merging

The system SHALL allow graph results to participate in the RRF score merger alongside FTS and vector results when graph retrieval is enabled.

#### Scenario: Three-source merge

- **WHEN** FTS, vector, and graph are all enabled and a result appears in multiple
- **THEN** its merged RRF score reflects all contributing source ranks and its `Explanation` lists each source

### Requirement: Graph retriever returns a subgraph

The system SHALL return a `SubGraph` value containing visited nodes and traversed edges, suitable for rendering by the CLI.

#### Scenario: Subgraph contains traversed edges

- **WHEN** expansion includes a `CALLS` edge from A to B
- **THEN** the returned `SubGraph.Edges` contains that edge with its `weight` and `context`
