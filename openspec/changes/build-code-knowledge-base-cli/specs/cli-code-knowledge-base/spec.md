## ADDED Requirements

### Requirement: CLI indexes a local repository

The system SHALL provide a CLI command that indexes a local source repository into a configured local CodeKG database.

#### Scenario: Index repository successfully

- **WHEN** a user runs the index command with a readable repository path and database path
- **THEN** the system parses supported source files, persists discovered entities and relations, and reports the number of files, entities, relations, and errors

#### Scenario: Reject missing repository path

- **WHEN** a user runs the index command with a path that does not exist
- **THEN** the system exits with a non-zero status and prints an actionable error

### Requirement: CLI queries indexed code

The system SHALL provide a CLI command that accepts a natural-language query and returns relevant entities, chunks, graph context, scores, and explanations from the local CodeKG database.

#### Scenario: Query returns ranked results

- **WHEN** a user runs the query command against a populated database
- **THEN** the system returns ranked retrieval results with source labels for vector, graph, and full-text matches

### Requirement: CLI inspects graph context

The system SHALL provide a CLI command that displays neighboring entities and relations for a selected entity within a bounded hop count.

#### Scenario: Graph command limits traversal depth

- **WHEN** a user requests graph context for an entity with `--hops 2`
- **THEN** the system returns only nodes and edges reachable within two hops

### Requirement: CLI manages repository metadata

The system SHALL provide CLI commands to list, inspect, and remove repositories registered in the local CodeKG database.

#### Scenario: List registered repositories

- **WHEN** a user lists repositories
- **THEN** the system shows repository ID, name, path or URL, branch, last commit, and last sync time when available
