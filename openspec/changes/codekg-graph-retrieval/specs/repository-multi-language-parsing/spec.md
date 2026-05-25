## MODIFIED Requirements

### Requirement: Parser registry selects parsers by extension

The system SHALL provide a `ParserRegistry` that returns the correct `LanguageParser` for a given file path based on registered extensions, and SHALL skip files for which no parser is registered. Each language parser SHALL stage `CALLS`, `EXTENDS`, and `IMPLEMENTS` candidates into `relations_unresolved` for cross-file resolution where the language supports those constructs.

#### Scenario: Java method call stages an unresolved CALLS row

- **WHEN** a Java method body invokes `service.start()`
- **THEN** the parser inserts a `relations_unresolved` row with `target_name="start"`, `target_qualified="service.start"` (when the receiver type is locally known), `type="CALLS"`

#### Scenario: Python class extends another locally

- **WHEN** a Python class declares `class Worker(Base):`
- **THEN** the parser inserts a `relations_unresolved` row with `target_name="Base"`, `type="EXTENDS"`
