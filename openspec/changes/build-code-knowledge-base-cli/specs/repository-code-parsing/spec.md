## ADDED Requirements

### Requirement: Parser discovers candidate files with repository filters

The system SHALL discover candidate source files using include languages, exclude path patterns, max file size, and test-file inclusion options.

#### Scenario: Excluded paths are skipped

- **WHEN** a repository contains files matching configured exclude patterns
- **THEN** the parser skips those files and does not persist entities or chunks for them

#### Scenario: Oversized files are skipped

- **WHEN** a source file exceeds the configured max file size
- **THEN** the parser records a non-fatal parse error and continues indexing the remaining files

### Requirement: Parser extracts code entities

The system SHALL parse supported languages into `CodeEntity` records for packages, files, functions, structs, interfaces, variables, and constants when the language grammar supports those constructs.

#### Scenario: Function entity is extracted

- **WHEN** the parser reads a supported source file containing a function
- **THEN** it emits a function entity with name, file path, language, start line, end line, signature, doc string when present, and optional body based on parse options

### Requirement: Parser extracts typed relations

The system SHALL emit `CodeRelation` records for supported relationships such as imports, containment, calls, implementations, embeddings, dependencies, returns, and accepts.

#### Scenario: File contains function

- **WHEN** a parsed file contains a function declaration
- **THEN** the parser emits a `CONTAINS` relation from the file entity to the function entity

### Requirement: Parser reports supported languages

The system SHALL expose supported parser languages through the `SupportedLanguages` interface.

#### Scenario: User requests supported languages

- **WHEN** a caller requests supported parser languages
- **THEN** the parser returns the configured language identifiers without requiring repository parsing
