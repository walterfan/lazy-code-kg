## ADDED Requirements

### Requirement: Parser supports Go via tree-sitter

The system SHALL parse Go source files using a tree-sitter Go grammar and emit `CodeEntity` records for packages, files, functions, methods, structs, interfaces, variables, and constants.

#### Scenario: Function entity is emitted

- **WHEN** the parser reads a Go file containing `func Add(a, b int) int { return a + b }`
- **THEN** it emits a function entity with name `Add`, qualified name `<package>.Add`, signature including parameter and return types, start/end lines, and the source language `go`

#### Scenario: Method entity is distinct from function

- **WHEN** the parser reads a Go file containing `func (s *Server) Start() error`
- **THEN** it emits a method entity with name `Start`, qualified name `<package>.Server.Start`, and metadata noting the receiver type

### Requirement: Parser emits CONTAINS and IMPORTS relations

The system SHALL emit a `CONTAINS` relation from each file entity to every entity declared in that file, and an `IMPORTS` relation from each file entity to a synthetic package entity for each imported path.

#### Scenario: File contains function

- **WHEN** a parsed Go file contains a function declaration
- **THEN** the parser emits a `CONTAINS` relation from the file entity to the function entity

#### Scenario: Import edge points at imported package

- **WHEN** a Go file imports `"fmt"`
- **THEN** the parser emits an `IMPORTS` relation from the file entity to a package entity whose qualified name is `fmt`

### Requirement: Entity IDs are stable and deterministic

The system SHALL compute entity IDs as `sha256(repoID + "\x00" + relPath + "\x00" + kind + "\x00" + qualifiedName + "\x00" + signatureHash)[:16]` (hex), where `signatureHash = sha256(normalizedSignature)[:8]`.

#### Scenario: ID survives unrelated re-parse

- **WHEN** the same Go file is parsed twice in two separate processes with no source changes
- **THEN** every emitted entity has the same ID in both runs

#### Scenario: ID changes when signature changes

- **WHEN** a function's parameter list changes between parses
- **THEN** the function entity ID in the second run differs from the first

### Requirement: Parser respects ParseOptions

The system SHALL honor `ExcludePaths`, `MaxFileSize`, `IncludeBody`, and `IncludeTests` when parsing a directory.

#### Scenario: Body is omitted by default

- **WHEN** a directory is parsed with `IncludeBody=false`
- **THEN** emitted entities have an empty `Body` field but populated `Signature` and `DocString`

#### Scenario: Test files are excluded by default

- **WHEN** a directory contains `foo.go` and `foo_test.go` and `IncludeTests=false`
- **THEN** entities are emitted only for `foo.go`
