# AGENTS.md

Lazy Rabbit Coder is a Go CLI and MCP-server project for indexing code repositories into a local knowledge base and graph for AI-agent queries.

## Read First

| File | Use |
| --- | --- |
| `README.md` | Project purpose, architecture direction, planned CLI shape, and current status. |
| `openspec/config.yaml` | OpenSpec project configuration and artifact rules. |
| `openspec/changes/` | Active and archived proposals, designs, and implementation tasks. |
| `internal/model/entity.go` | Core data contracts for entities, relations, chunks, repositories, and retrieval results. |
| `internal/parser/parser.go` | Parser interface and parsing options boundary. |

Recommended AI reading order:

1. Read `README.md` for product direction and current implementation status.
2. Read `internal/model/entity.go` before changing storage, retrieval, or MCP payloads.
3. Read `internal/parser/parser.go` before changing repository scan or tree-sitter behavior.
4. Read the relevant `openspec/changes/<change-id>/` files before implementing proposed work.

## Repository Layout

```text
.
├── api/                 # Future API contracts and MCP schemas
├── cmd/
│   ├── codekg/          # Planned CLI entry point for indexing/querying
│   └── server/          # Planned server/MCP entry point
├── config/              # Future runtime config examples
├── deploy/              # Future packaging/deployment helpers
├── docs/                # Project documentation
├── internal/
│   ├── enricher/        # Planned LLM summary and embedding enrichment
│   ├── generator/       # Planned graph/doc generation helpers
│   ├── model/           # Current public data contracts inside the app boundary
│   ├── parser/          # Current parser interface and options
│   ├── retriever/       # Planned hybrid retrieval logic
│   ├── store/           # Planned SQLite/sqlite-vec persistence
│   └── syncer/          # Planned repository scan and incremental sync logic
├── openspec/            # Spec-driven change proposals, designs, and tasks
└── scripts/             # Project helper scripts
```

## Commands

Run commands from the repository root.

```bash
# Format all Go packages.
go fmt ./...

# Run all Go tests.
go test ./...

# Run all tests with the race detector (use whenever syncer/, store/, or
# retriever/ change).
go test -race ./...

# Build everything. Drop -buildvcs=false when invoked inside a git checkout.
go build -buildvcs=false ./...

# Build the CLI binary.
go build -buildvcs=false -o codekg ./cmd/codekg

# Install the CLI binary. Defaults to ~/.local/bin/codekg; override with
# --bin-dir DIR or CODEKG_INSTALL_DIR=DIR.
./scripts/install.sh

# Initialize and incrementally update a repository knowledge base (SQLite)
# into the default per-repo DB at $XDG_CACHE_HOME/codekg/<repo-hash>.db.
# Pass --db PATH to override.
./codekg init /path/to/repo
./codekg update /path/to/repo
./codekg init /path/to/repo --resolve   # init and resolve staged graph edges
./codekg update /path/to/repo --resolve # update and resolve staged graph edges
./codekg resolve /path/to/repo          # rerun only graph relation resolution
./codekg list                           # list indexed entities and paths
./codekg list --kind function,class     # filter listed entity kinds

# GraphRAG-style query: keyword + available vector + graph expansion merged by RRF.
./codekg query "Authenticate" --db /path/to/your.db
./codekg query "session token" --json --limit 5
./codekg query "what's the entry point" --verbose

# LLM-backed answer generation. Unlike query, agent sends selected retrieved
# context to the configured LLM provider and returns a concise cited answer.
./codekg agent "what's the entry point"
./codekg agent "what's the entry point" --show-context
./codekg agent "what's the flow of graph query" --verbose # print LLM request/response
./codekg agent "what's the entry point" --json
CODEKG_ENRICHMENT_LLM_PROVIDER=codex-cli ./codekg agent "what's the entry point"

# Vector embeddings (codekg-vector-embeddings). EMBEDDING_URL,
# EMBEDDING_MODEL, EMBEDDING_API_KEY (or enrichment.embedding.* in
# config.yaml) drive an OpenAI-compatible embedding provider. A .env in
# the current working directory is auto-loaded (real env vars always
# win); pass --env-file PATH to load a specific file. KNN runs through
# modernc.org/sqlite/vec — pure Go, no CGO.
./codekg embed --dry-run               # plan only, no HTTP call
./codekg embed --limit 1000            # batch and persist embeddings

# Hybrid query controls.
./codekg query "where is auth enforced" --limit 10
./codekg query "Authenticate" --no-vector --max-hops 0 # keyword-only

# Graph retrieval (codekg-graph-retrieval).
./codekg graph --entity auth.Authenticate --hops 2 --rel CALLS
./codekg graph --entity auth.Authenticate --format mermaid
./codekg query "Authenticate" --max-hops 1

# LLM enrichment (codekg-llm-enrichment). Indexing and query remain offline-only;
# enrich and agent send selected entity content to the configured provider.
# Use provider=openai-compatible for HTTP APIs, or provider=codex-cli to run
# `codex exec` locally without LLM_API_KEY.
./codekg enrich --repo . --dry-run --kind function --limit 20
./codekg enrich --repo . --kind function --limit 20

# Deferred commands return an actionable error naming the change that will
# implement them (codekg-mcp-server, etc.).
./codekg --help
```

OpenSpec commands:

```bash
# Create a new change proposal.
openspec new change "<change-id>"

# Check artifact status for a change.
openspec status --change "<change-id>"

# Read artifact-specific generation instructions.
openspec instructions proposal --change "<change-id>" --json
openspec instructions design --change "<change-id>" --json
openspec instructions tasks --change "<change-id>" --json
```

The CLI binary is `codekg` (built from `cmd/codekg/`). Tier-1
(`codekg-cli-foundation`) ships `codekg init|update`, `codekg list`, and `codekg query`
end-to-end backed by SQLite + FTS5. `codekg-multi-language-parsers`
adds Java, Python, TypeScript/TSX, JavaScript/JSX, and C++ parsers
behind a per-extension `parser.ParserRegistry`, plus the `codekg parsers`
subcommand for introspection. `codekg-vector-embeddings` adds the
`codekg embed` subcommand, an OpenAI-compatible embedding provider
under `internal/enricher/embedding`, sqlite-vec storage via
`modernc.org/sqlite/vec` in `internal/store/sqlite/vec.go`, and
GraphRAG-style `codekg query` defaults to keyword plus available vector plus
graph expansion, merged with RRF; `--verbose` shows per-source results.
`codekg-graph-retrieval`
adds `codekg init|update --resolve`, `codekg resolve`, `codekg graph`, and
graph-backed query expansion; unresolved CALLS/EXTENDS/IMPLEMENTS candidates are
staged in `relations_unresolved`, then bound heuristically by exact qualified
name, qualified-name suffix, and repo-wide bare-name matching. `codekg-llm-enrichment`
adds `codekg enrich`, OpenAI-compatible chat completions under
`internal/enricher/llm`, prompt-hash idempotency, and summary persistence into
`entities.summary` (already covered by FTS5). `codekg-agent-answer`
adds `codekg agent`, which reuses GraphRAG retrieval, sends bounded retrieved
context to the configured LLM provider, and returns concise cited answers.
Use `--verbose` to inspect the LLM request prompt and response. Supported LLM
providers are `openai-compatible` and `codex-cli`; `codex-cli` invokes
`codex exec --skip-git-repo-check --color never -` with the prompt on stdin.
Command skeletons
for `repo list|show|remove` and `mcp` still return a
"tracked by ..." error until later OpenSpec changes deliver them.
A root `Makefile` wraps the common `go` invocations (run `make help` to
list targets); `make build`, `make test`, `make test-race`, and `make fmt`
mirror the commands in this section verbatim. `scripts/install.sh` builds and
installs `codekg`, defaulting to `~/.local/bin/codekg`. There is still no
`justfile`.

Build tags `codekg_no_java`, `codekg_no_python`, `codekg_no_tsjs`,
`codekg_no_cpp` produce slimmer binaries by omitting the corresponding
tree-sitter grammar.

## Conventions

- Use Go 1.25.8 as declared in `go.mod`.
- Keep domain contracts in `internal/model` small and serializable; they are shared by parser, storage, retrieval, and future MCP layers.
- Keep parser code behind the `LanguageParser` + `ParserRegistry` interfaces in `internal/parser`; tree-sitter implementation details should not leak into consumers. The legacy `CodeParser` interface is retained for backward compatibility but is not used by the indexer.
- Prefer explicit entity and relation types over free-form strings when adding graph semantics.
- Preserve JSON tags on model structs unless an OpenSpec proposal covers a wire/storage format change.
- Use `gofmt` for formatting; do not hand-align struct fields or imports.
- Keep logs and examples free of source code secrets, API keys, tokens, and private repository contents.
- Treat generated embeddings as derived data; do not commit local SQLite databases or vector cache files.

## Danger Zones

- `internal/model/entity.go`: changes can affect parser output, storage schema, retrieval results, and MCP tool responses.
- `internal/parser/parser.go`: changes define repository parsing semantics and should remain language-agnostic at the interface boundary.
- Future `internal/store` migrations: SQLite/sqlite-vec schema changes need an OpenSpec design before implementation.
- Future MCP tool contracts under `api/` or `cmd/server`: update specs and README examples together.
- Any code that sends snippets to an LLM or embedding API: document privacy behavior and filtering rules before wiring network calls.

## Change Workflow

Use OpenSpec before implementing behavior that changes CLI commands, MCP contracts, parsing semantics, storage schema, retrieval ranking, or LLM/embedding API behavior.

1. Create or continue an OpenSpec change under `openspec/changes/<change-id>/`.
2. Fill `proposal.md`, `design.md`, and `tasks.md` until the change is apply-ready.
3. Implement tasks in small commits, keeping code changes aligned with the accepted design.
4. Run `go fmt ./...`, `go test ./...`, and `go build ./...` before handing off.
5. Update `README.md` and this file when commands, layout, or agent workflow changes.

## Implementation Notes

- The project is currently a scaffold. Prefer adding the smallest implementation slice that proves the contract rather than broad placeholder abstractions.
- For storage work, use structured SQLite access and sqlite-vec APIs instead of ad hoc serialization.
- For search work, keep full-text, vector, and graph retrieval independently testable before combining scores.
- For MCP work, keep stdio behavior deterministic and avoid logging protocol noise to stdout.

## Keeping This File Useful

Update `AGENTS.md` when:

- A real CLI command is added under `cmd/`.
- A test, lint, build, or packaging command changes.
- OpenSpec workflow or artifact names change.
- A new durable architecture document or project knowledge base page is added.

<!-- last_updated: 2026-05-25 -->
