## ADDED Requirements

### Requirement: Store persists repositories and sync metadata

The system SHALL persist repository identity, local path or URL, branch, last commit, last sync time, and indexing configuration in SQLite.

#### Scenario: Repository registration is stored

- **WHEN** a repository is indexed for the first time
- **THEN** the store creates or updates a repository record with sync metadata

### Requirement: Store persists entities, chunks, and relations

The system SHALL persist parsed `CodeEntity`, `CodeChunk`, and `CodeRelation` records in SQLite with stable IDs that can be used across retrieval and graph traversal.

#### Scenario: Entity and relation persistence

- **WHEN** parsing emits entities and relations for a file
- **THEN** the store writes those records transactionally so relations do not reference missing entities

### Requirement: Store supports vector search

The system SHALL store embeddings for entities or chunks using sqlite-vec or an equivalent SQLite vector extension.

#### Scenario: Vector query returns nearest chunks

- **WHEN** a query embedding is supplied
- **THEN** the store returns nearest chunks or entities ordered by vector similarity

### Requirement: Store supports full-text search

The system SHALL index searchable text from names, signatures, doc strings, summaries, and chunk content for full-text search.

#### Scenario: Keyword query returns matching entities

- **WHEN** a keyword appears in an indexed signature or summary
- **THEN** full-text search returns the matching entity or chunk with a source label

### Requirement: Store validates required extensions

The system SHALL validate SQLite extension availability before running vector operations.

#### Scenario: sqlite-vec unavailable

- **WHEN** vector search is requested and sqlite-vec is unavailable
- **THEN** the system returns an actionable error without corrupting the database
