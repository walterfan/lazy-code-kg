## ADDED Requirements

### Requirement: codekg_index tool indexes a repository

The system SHALL expose an MCP tool `codekg_index` that accepts `{repo_path, db_path?, resolve?}` and returns indexed counts plus the resulting `repo_id`.

#### Scenario: Index tool succeeds

- **WHEN** an MCP client calls `codekg_index` with a valid `repo_path`
- **THEN** the server indexes the repository using the same service as the CLI and returns counts of files, entities, relations, chunks, and errors

### Requirement: codekg_query tool runs hybrid retrieval

The system SHALL expose an MCP tool `codekg_query` that accepts `{text, limit?, sources?, max_hops?, db_path?}` and returns ranked results with explanations.

#### Scenario: Query tool merges sources

- **WHEN** an MCP client calls `codekg_query` with `sources=["fulltext","vector"]` against a DB that has embeddings for the configured model
- **THEN** the response contains merged FTS + vector results with per-source rank in the `explanation`

### Requirement: codekg_graph tool returns a subgraph

The system SHALL expose an MCP tool `codekg_graph` that accepts `{entity, hops?, rels?, direction?, db_path?}` and returns a subgraph of nodes and edges.

#### Scenario: Hops are bounded

- **WHEN** an MCP client calls `codekg_graph` with `hops=1`
- **THEN** the returned subgraph contains only the seed and direct neighbors

### Requirement: codekg_get_entity tool fetches one entity

The system SHALL expose an MCP tool `codekg_get_entity` that accepts `{entity_id?, qualified_name?, db_path?}` and returns the matching `CodeEntity` or a typed error.

#### Scenario: Lookup by ID

- **WHEN** an MCP client calls `codekg_get_entity` with a known `entity_id`
- **THEN** the response contains the corresponding entity record

### Requirement: codekg_list_repos tool lists indexed repositories

The system SHALL expose an MCP tool `codekg_list_repos` that returns the repositories registered in the given (or default) database.

#### Scenario: List returns registered repos

- **WHEN** an MCP client calls `codekg_list_repos` against a DB with two indexed repos
- **THEN** the response contains both repos' ID, name, abs_path, branch, and last_sync

### Requirement: codekg_parsers tool reports parser matrix

The system SHALL expose an MCP tool `codekg_parsers` that returns the registered language parsers with their extensions and relation guarantees, identical to the `codekg parsers` CLI output.

#### Scenario: Parsers tool returns matrix

- **WHEN** an MCP client calls `codekg_parsers`
- **THEN** the response contains one entry per registered language with extensions and relation types
