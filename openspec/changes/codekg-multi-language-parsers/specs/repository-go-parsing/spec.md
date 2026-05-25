## MODIFIED Requirements

### Requirement: Parser supports Go via tree-sitter

The system SHALL parse Go source files using a tree-sitter Go grammar and emit `CodeEntity` records for packages, files, functions, methods, structs, interfaces, variables, and constants. The Go parser SHALL be registered with the shared `ParserRegistry` rather than invoked directly by the indexer.

#### Scenario: Go parser is selected via registry

- **WHEN** the registry is asked for a parser for `main.go`
- **THEN** it returns the Go parser, and the indexer invokes that parser for Go entity extraction

#### Scenario: Function entity is emitted

- **WHEN** the parser reads a Go file containing `func Add(a, b int) int { return a + b }`
- **THEN** it emits a function entity with name `Add`, qualified name `<package>.Add`, signature including parameter and return types, start/end lines, and the source language `go`
