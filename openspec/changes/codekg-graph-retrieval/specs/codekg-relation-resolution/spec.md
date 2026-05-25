## ADDED Requirements

### Requirement: Parsers emit unresolved cross-file relations

The system SHALL persist cross-file relation candidates (`CALLS`, `EXTENDS`, `IMPLEMENTS`) into a `relations_unresolved` staging table during parsing, capturing the source entity, the textual target name, the qualified target when known, and a short context snippet.

#### Scenario: Call site stages an edge

- **WHEN** a Go function calls `fmt.Println(...)` in a parsed file
- **THEN** the parser inserts a `relations_unresolved` row with `target_qualified="fmt.Println"`, `type="CALLS"`

### Requirement: Resolver binds unresolved relations to entity IDs

The system SHALL provide a resolver that walks `relations_unresolved`, looks up matching entities in `entities`, and inserts resolved edges into `relations`. Resolution rules apply in this order: exact qualified-name match → import-scoped suffix match → repo-wide name match.

#### Scenario: Single match resolves with weight 1.0

- **WHEN** an unresolved row has exactly one qualified-name match
- **THEN** the resolver inserts one `relations` row with `weight=1.0` and removes the staging row

#### Scenario: Multiple matches split weight

- **WHEN** an unresolved row matches N entities by name
- **THEN** the resolver inserts N rows each with `weight=1/N` and removes the staging row

#### Scenario: No match preserves staging row

- **WHEN** an unresolved row has no matching entity
- **THEN** the row remains in `relations_unresolved` and is reported in the resolver summary

### Requirement: Resolution is opt-in via --resolve

The system SHALL run resolution only when invoked via `codekg index --resolve` or `codekg resolve <repo>`.

#### Scenario: Default index skips resolution

- **WHEN** `codekg index <repo>` is run without `--resolve`
- **THEN** the `relations_unresolved` table is populated but `relations` contains only intra-file edges
