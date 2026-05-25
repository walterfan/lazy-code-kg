## MODIFIED Requirements

### Requirement: Parser emits CONTAINS and IMPORTS relations

The system SHALL emit a `CONTAINS` relation from each file entity to every entity declared in that file, an `IMPORTS` relation from each file entity to a synthetic package entity for each imported path, and SHALL stage `CALLS` candidate edges into `relations_unresolved` for each call expression resolvable to a name or qualified name.

#### Scenario: Go call stages an unresolved CALLS row

- **WHEN** a Go function body contains `fmt.Println("x")`
- **THEN** the parser inserts a `relations_unresolved` row with `source_id` of the enclosing function, `target_qualified="fmt.Println"`, `type="CALLS"`
