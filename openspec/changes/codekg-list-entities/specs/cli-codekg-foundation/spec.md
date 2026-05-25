## ADDED Requirements

### Requirement: CLI lists indexed entities

The system SHALL provide a top-level `codekg list` command that lists indexed entities and their source paths from the selected knowledge database.

#### Scenario: List indexed entities as a table

- **WHEN** a user runs `codekg list` against a database containing indexed entities
- **THEN** the CLI prints each entity's kind, qualified name or name, and source path with line range

#### Scenario: List indexed entities as JSON

- **WHEN** a user runs `codekg list --json`
- **THEN** the CLI emits a JSON array of entity records

#### Scenario: Filter listed entities

- **WHEN** a user passes `--repo`, `--kind`, or `--limit`
- **THEN** the CLI restricts the listed entities to those filters
