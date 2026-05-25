## ADDED Requirements

### Requirement: Query command returns FTS5 keyword matches

The system SHALL accept a free-text query string and return ranked entity matches from the FTS5 index, each labeled with source `"fulltext"`.

#### Scenario: Token in signature matches

- **WHEN** an entity's signature contains the query token
- **THEN** the query command returns that entity with a BM25-derived score and `source="fulltext"`

#### Scenario: No matches returns empty result and exit 0

- **WHEN** no entity or chunk matches the query
- **THEN** the CLI prints an empty result block and exits with status 0

### Requirement: Query command supports a result limit

The system SHALL accept `--limit N` (default 10) and return at most N results.

#### Scenario: Limit is enforced

- **WHEN** `codekg query foo --limit 3` is run against a database with 50 matches
- **THEN** the output contains exactly 3 results

### Requirement: Query command rejects use without a database

The system SHALL exit with a non-zero status and an actionable error when the database file does not exist or has no `schema_migrations` row.

#### Scenario: Missing database

- **WHEN** `codekg query foo --db /tmp/missing.db` is run
- **THEN** the CLI exits with status 1 and prints a message instructing the user to run `codekg index` first
