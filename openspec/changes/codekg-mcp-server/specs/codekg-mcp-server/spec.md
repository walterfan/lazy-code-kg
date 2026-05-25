## ADDED Requirements

### Requirement: MCP server runs over stdio

The system SHALL provide `codekg mcp` that runs an MCP server over stdin/stdout for local AI-agent clients, reading JSON-RPC requests from stdin and writing JSON-RPC responses to stdout.

#### Scenario: Server starts and responds to initialize

- **WHEN** an MCP client sends an `initialize` request to `codekg mcp`
- **THEN** the server responds with its server info and tool capabilities

### Requirement: MCP server keeps stdout protocol-clean

The system SHALL NOT write any non-protocol bytes to stdout while running in `mcp` mode. All logs, progress, and diagnostics SHALL go to stderr or to the configured `log_path`.

#### Scenario: Indexing progress goes to stderr

- **WHEN** an MCP client invokes `codekg_index` and the indexer would print progress
- **THEN** progress messages appear on stderr only; stdout contains only JSON-RPC frames

#### Scenario: Errors do not corrupt stdout

- **WHEN** an internal error occurs while handling a tool call
- **THEN** the server returns a JSON-RPC error response on stdout and writes the diagnostic to stderr only

### Requirement: MCP errors are structured with stable codes

The system SHALL return JSON-RPC errors whose `data` field includes a stable string `code` from the documented set (`invalid_path`, `missing_database`, `embedding_model_mismatch`, `provider_config_missing`, `retrieval_failed`, `entity_ambiguous`, `entity_not_found`, `unsupported_language`, `not_implemented`).

#### Scenario: Missing database returns a typed error

- **WHEN** an MCP client calls `codekg_query` against a DB path that does not exist
- **THEN** the response is a JSON-RPC error whose `data.code` is `missing_database` and whose `data` includes the offending path

#### Scenario: Ambiguous entity returns candidates

- **WHEN** `codekg_get_entity` is called with a `qualified_name` that matches multiple entities
- **THEN** the response is a JSON-RPC error with `data.code = entity_ambiguous` and `data.candidates` listing IDs and qualified names
