## ADDED Requirements

### Requirement: Store provides versioned schema migrations

The system SHALL apply SQL schema migrations on first connection and record applied versions in a `schema_migrations` table.

#### Scenario: First run applies the initial schema

- **WHEN** the CLI opens a database file that does not exist
- **THEN** the store creates the file, applies migration `0001_init.sql`, and records version `1` in `schema_migrations`

#### Scenario: Second run is a no-op

- **WHEN** the CLI opens a database whose `schema_migrations` table already contains version `1`
- **THEN** the store does not re-apply the migration and does not raise an error

### Requirement: Store persists repositories, files, entities, relations, and chunks transactionally

The system SHALL persist `Repository`, file-sync, `CodeEntity`, `CodeRelation`, and `CodeChunk` records in a single transaction per file change so relations never reference missing entities.

#### Scenario: Transaction rolls back on relation failure

- **WHEN** a write batch includes a relation whose target entity is missing
- **THEN** the transaction rolls back and no entities or relations from that batch are visible to subsequent reads

### Requirement: Store tracks file-level sync metadata

The system SHALL record per-file `content_sha256`, `size_bytes`, `mtime`, and `last_indexed_at` in a `files` table keyed by `(repo_id, rel_path)`.

#### Scenario: Unchanged file is skipped on re-index

- **WHEN** a file's `content_sha256` and `size_bytes` match the previously stored values
- **THEN** the indexer does not re-parse that file and does not modify its entities

#### Scenario: Removed file's entities are deleted

- **WHEN** a file present in `files` is no longer found on disk during a re-index
- **THEN** all entities, relations, and chunks scoped to that file are deleted in the same transaction that removes the `files` row

### Requirement: Store provides FTS5 keyword search

The system SHALL maintain FTS5 virtual tables for entities (over `name`, `qualified_name`, `signature`, `doc_string`, `summary`) and chunks (over `content`), kept in sync with their base tables via triggers.

#### Scenario: Keyword query returns matching entities

- **WHEN** a caller searches for a token present in an indexed entity's `signature`
- **THEN** the store returns that entity with a non-zero BM25 score and a source label of `"fulltext"`

### Requirement: Store reserves embedding metadata for tier-2

The system SHALL create an empty `embeddings` table with columns `(owner_kind, owner_id, provider, model, dimension, content_sha256, created_at)` so tier-2 vector storage can extend it without a destructive migration.

#### Scenario: Embeddings table exists but is unused

- **WHEN** the schema is applied
- **THEN** the `embeddings` table exists and contains zero rows after any tier-1 indexing run
