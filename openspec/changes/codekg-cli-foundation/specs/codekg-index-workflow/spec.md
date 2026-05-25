## ADDED Requirements

### Requirement: Index command discovers candidate files

The system SHALL discover candidate source files using ripgrep when `rg` is available on `PATH`, and a pure-Go walker honoring `.gitignore` when `rg` is not available.

#### Scenario: rg and Go walker produce the same file set

- **WHEN** both discoverers are run against the same fixture repository with the same options
- **THEN** they return the same set of relative file paths

#### Scenario: Missing rg falls back silently

- **WHEN** `rg` is not installed on the host
- **THEN** the indexer uses the Go walker without printing a warning, and indexing proceeds normally

### Requirement: Index workflow is incremental

The system SHALL re-parse only files whose `content_sha256` differs from the stored value, and SHALL delete entities, relations, and chunks for files that no longer exist or whose content changed.

#### Scenario: Second index of unchanged repo is a no-op

- **WHEN** `codekg index <path>` is run twice with no source changes between runs
- **THEN** the second run reports zero added, zero changed, zero removed files and zero new entities

#### Scenario: Renamed file produces add+remove

- **WHEN** a file is renamed between two index runs
- **THEN** the second run reports the old path as removed and the new path as added, and the old entities are deleted

### Requirement: Index command reports counts

The system SHALL print a final summary including counts of files scanned, files added, files changed, files removed, entities written, relations written, chunks written, and parse errors.

#### Scenario: Summary printed on success

- **WHEN** `codekg index <path>` completes successfully
- **THEN** the last line of stdout contains the eight counts in a stable, machine-greppable format

### Requirement: Index command rejects invalid input

The system SHALL exit with a non-zero status and an actionable error message when the repository path does not exist, is not a directory, or is unreadable.

#### Scenario: Missing path

- **WHEN** `codekg index /does/not/exist` is run
- **THEN** the CLI exits with status 1 and prints an error including the offending path
