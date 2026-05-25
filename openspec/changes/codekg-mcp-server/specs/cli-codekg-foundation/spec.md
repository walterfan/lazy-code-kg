## MODIFIED Requirements

### Requirement: CLI exposes the full command surface with help text

The system SHALL register the subcommands `index`, `query`, `graph`, `repo list`, `repo show`, `repo remove`, and `mcp`, each with help text describing its purpose. The `mcp` subcommand SHALL run the stdio MCP server (no longer returns "not yet implemented").

#### Scenario: codekg mcp starts the server

- **WHEN** a user runs `codekg mcp` and pipes a JSON-RPC `initialize` request to stdin
- **THEN** the CLI starts the MCP server and writes the response on stdout
