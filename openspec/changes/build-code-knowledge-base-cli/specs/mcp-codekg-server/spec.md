## ADDED Requirements

### Requirement: MCP server runs over stdio

The system SHALL provide a command that runs an MCP server over stdin/stdout for local AI-agent clients.

#### Scenario: Start MCP server

- **WHEN** a user runs the MCP server command
- **THEN** the system starts a stdio MCP server and reserves stdout for protocol messages only

### Requirement: MCP exposes repository indexing

The system SHALL expose an MCP tool that indexes a local repository using the same service layer as the CLI index command.

#### Scenario: MCP index tool succeeds

- **WHEN** an MCP client calls the index tool with a readable repository path
- **THEN** the server indexes the repository and returns indexed file, entity, relation, and error counts

### Requirement: MCP exposes code queries

The system SHALL expose an MCP tool that queries the local CodeKG using the same retrieval service as the CLI query command.

#### Scenario: MCP query tool returns context

- **WHEN** an MCP client asks a natural-language question
- **THEN** the server returns ranked code context, graph context, scores, and explanations in a structured response

### Requirement: MCP exposes entity lookup and graph traversal

The system SHALL expose MCP tools for looking up entities by ID or name and traversing graph neighbors with a bounded hop count.

#### Scenario: MCP graph traversal limits hops

- **WHEN** an MCP client requests graph context with a max hop count
- **THEN** the server returns only nodes and edges within that hop count

### Requirement: MCP errors are structured

The system SHALL return structured MCP errors for invalid paths, missing databases, unsupported languages, provider configuration failures, and retrieval failures.

#### Scenario: Missing database

- **WHEN** an MCP client calls a query tool before a database is configured or created
- **THEN** the server returns a structured error explaining how to index or configure a database
