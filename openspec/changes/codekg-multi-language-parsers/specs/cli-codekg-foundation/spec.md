## ADDED Requirements

### Requirement: CLI exposes a parsers subcommand

The system SHALL provide `codekg parsers` that prints the registered parsers, their file extensions, and the relation types each parser emits.

#### Scenario: Parsers command lists registered languages

- **WHEN** a user runs `codekg parsers`
- **THEN** the CLI prints one line per registered language with its extensions and relation matrix
