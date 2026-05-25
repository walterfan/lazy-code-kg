## ADDED Requirements

### Requirement: Query intent parser classifies intent

The system SHALL classify a natural-language query into one of `search`, `explain`, `impact`, `trace` using lightweight heuristics, and SHALL return a `QueryIntent` containing the original query, intent type, candidate entity names, and keywords.

#### Scenario: Impact intent detected

- **WHEN** the query is "what depends on Service.Start"
- **THEN** the parser returns `IntentType="impact"` and `Entities` includes `Service.Start`

#### Scenario: Explain intent detected

- **WHEN** the query is "explain how Authenticator works"
- **THEN** the parser returns `IntentType="explain"` and `Entities` includes `Authenticator`

#### Scenario: Default to search

- **WHEN** the query has no recognized intent verb
- **THEN** the parser returns `IntentType="search"`

### Requirement: Entity candidates are validated against the index

The system SHALL only include in `Entities` those candidate names that appear (by exact or suffix qualified-name match) in the indexed entities table.

#### Scenario: Unknown candidate is dropped

- **WHEN** a query mentions a name that does not appear in the entities table
- **THEN** the candidate is omitted from `QueryIntent.Entities`
