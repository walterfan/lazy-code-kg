## ADDED Requirements

### Requirement: CLI binary is named codekg

The system SHALL build a CLI binary named `codekg` from `cmd/codekg/`.

#### Scenario: Binary builds and reports version

- **WHEN** a user runs `go build ./cmd/codekg` and then runs `codekg --version`
- **THEN** the binary prints a non-empty version string and exits with status 0

### Requirement: CLI loads layered config

The system SHALL load configuration from a YAML file, environment variables prefixed with `CODEKG_`, and CLI flags, with flags overriding env overriding file.

#### Scenario: Flag overrides env overrides file

- **WHEN** the config file sets `database.path` to one value, `CODEKG_DATABASE_PATH` is set to a second value, and `--db` is passed with a third value
- **THEN** the third value is used at runtime

#### Scenario: Missing config file is not an error

- **WHEN** no config file exists at the default path and no `--config` flag is passed
- **THEN** the CLI runs using built-in defaults without printing an error

### Requirement: CLI exposes the full command surface with help text

The system SHALL register the subcommands `index`, `query`, `graph`, `repo list`, `repo show`, `repo remove`, and `mcp`, each with help text describing its purpose, even when the implementation is deferred to a later change.

#### Scenario: Deferred commands return a clear error

- **WHEN** a user runs a command whose implementation is deferred (e.g., `codekg mcp`)
- **THEN** the CLI exits with a non-zero status and prints a message naming the change that will implement it (e.g., "not yet implemented; tracked by codekg-mcp-server")

#### Scenario: Help text is available before implementation

- **WHEN** a user runs `codekg <subcommand> --help`
- **THEN** the CLI prints help text for that subcommand regardless of whether the runtime is implemented

### Requirement: CLI uses XDG cache for the default database path

The system SHALL default the database path to `$XDG_CACHE_HOME/codekg/<repo-hash>.db`, falling back to `$HOME/.cache/codekg/<repo-hash>.db` when `XDG_CACHE_HOME` is unset, where `<repo-hash>` is `sha256(absoluteRepoPath)[:12]`.

#### Scenario: Default database path uses repo hash

- **WHEN** a user runs `codekg index /tmp/repo-A` without `--db`
- **THEN** the database file is created under `$XDG_CACHE_HOME/codekg/<hash>.db` where the hash is derived from `/tmp/repo-A`

#### Scenario: --db flag overrides the default

- **WHEN** a user passes `--db /tmp/custom.db`
- **THEN** the CLI reads and writes that file regardless of the default path
