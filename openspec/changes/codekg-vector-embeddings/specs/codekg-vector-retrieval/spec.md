## ADDED Requirements

### Requirement: Vector retrieval returns nearest chunks

The system SHALL embed the user's query with the configured `(provider, model)` and return the top-K nearest chunks from the matching sqlite-vec virtual table.

#### Scenario: Query returns ranked chunks

- **WHEN** `codekg query "auth flow" --vector --limit 5` is run against a database containing embeddings for the configured model
- **THEN** the CLI returns up to 5 chunks ordered by vector similarity, each tagged with `source="vector"`

### Requirement: Retriever rejects model/provider mismatch

The system SHALL reject vector queries when no `(provider, model)` virtual table exists for the configured model.

#### Scenario: Wrong model

- **WHEN** the user configures `model: text-embedding-3-large` but only `text-embedding-3-small` embeddings exist
- **THEN** the CLI exits with a non-zero status and prints "No embeddings exist for provider X model Y. Run `codekg embed --provider X --model Y` first."

### Requirement: Retriever merges sources with RRF

The system SHALL merge results from FTS and vector retrieval using reciprocal rank fusion with `k=60` and weight 1.0 per source by default, and SHALL include each contributing source's rank in the result `Explanation`.

#### Scenario: Result explains contributing sources

- **WHEN** a result appears in both FTS and vector results
- **THEN** its `Explanation` lists `fulltext rank=N`, `vector rank=M`, and the merged RRF score

### Requirement: Source toggles disable retrieval branches

The system SHALL accept `--no-fulltext`, `--no-vector` flags (and respect `SearchOptions.EnableFullText`, `EnableVector`) to disable the corresponding retrieval source.

#### Scenario: --no-vector disables vector branch

- **WHEN** `codekg query foo --no-vector` is run
- **THEN** no embedding API call is made and only FTS results are returned
