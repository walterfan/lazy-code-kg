## ADDED Requirements

### Requirement: Store loads sqlite-vec at startup

The system SHALL load the sqlite-vec extension when opening the database and SHALL exit with an actionable error if the extension is unavailable and any vector operation is requested.

#### Scenario: sqlite-vec missing during embed

- **WHEN** sqlite-vec cannot be loaded and the user runs `codekg embed`
- **THEN** the CLI exits with a non-zero status and prints installation instructions for sqlite-vec

#### Scenario: sqlite-vec missing during FTS-only query

- **WHEN** sqlite-vec cannot be loaded and the user runs `codekg query foo` (no `--vector`)
- **THEN** the CLI proceeds with FTS-only retrieval and does not error

### Requirement: Store creates per-(provider, model) virtual tables

The system SHALL create one sqlite-vec virtual table per distinct `(provider, model, dimension)` tuple on demand, named deterministically, and SHALL maintain a `vec_chunks_index` join table mapping `(vec_table, rowid) → chunk_id`.

#### Scenario: New model creates new virtual table

- **WHEN** the user embeds chunks with a model that has not been used before
- **THEN** the store creates `vec_chunks_<provider>_<model>` if absent and inserts vectors there

### Requirement: Store records embedding metadata

The system SHALL populate the `embeddings` table with `(owner_kind, owner_id, provider, model, dimension, content_sha256, created_at)` for every stored vector.

#### Scenario: Re-embed unchanged chunk is a no-op

- **WHEN** a chunk's `content_sha256` matches an existing row in `embeddings` for the target `(provider, model)`
- **THEN** the embedder skips the network call and does not insert a duplicate vector

### Requirement: Store rejects mixing dimensions in one virtual table

The system SHALL refuse to insert a vector whose dimension does not match the virtual table's declared dimension.

#### Scenario: Dimension mismatch

- **WHEN** an attempt is made to insert a 3072-dim vector into a virtual table created for 1536 dims
- **THEN** the store returns an error and does not modify the table
