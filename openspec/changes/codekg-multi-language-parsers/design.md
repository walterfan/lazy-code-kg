## Context

Tier-1 hard-codes a single Go parser inside the index workflow. Adding four more languages naively would either bloat the index workflow with `switch lang` blocks or duplicate orchestration. This change introduces a registry so each language is self-contained and the workflow stays language-agnostic.

## Goals / Non-Goals

**Goals:**

- Single `ParserRegistry` boundary for the index workflow.
- Per-language parsers each owning their tree-sitter queries, entity mapping, and relation extraction.
- Documented per-language relation matrix so users know what to expect.
- Tier-1 ID scheme works unchanged once `qualifiedName` is defined per language.

**Non-Goals:**

- No cross-language relation resolution (e.g., Python calling C++ via FFI). Out of scope.
- No incremental tree-sitter editing optimizations; we re-parse changed files in full (already cheap).
- No semantic analysis (type inference, symbol resolution beyond syntactic scope).

## Decisions

### Parser registry keyed by file extension with language override

```go
type LanguageParser interface {
    Language() string
    Extensions() []string
    Parse(ctx context.Context, repoID, relPath string, src []byte, opts ParseOptions) ([]model.CodeEntity, []model.CodeRelation, error)
}

type ParserRegistry interface {
    Register(p LanguageParser)
    For(relPath string) (LanguageParser, bool)
    Languages() []string
}
```

The index workflow resolves `For(relPath)` and skips files with no matching parser (counted in the parse-error/skip total).

Alternative considered: content-sniffing for shebang/file-type. Rejected for tier-2: extension-based is simpler and matches `rg`'s ignore behavior.

### Per-language relation guarantees (tier-2 baseline)

| Relation     | Go  | Java | Python | TS/JS | C++ |
|--------------|-----|------|--------|-------|-----|
| `CONTAINS`   | yes | yes  | yes    | yes   | yes |
| `IMPORTS`    | yes | yes  | yes    | yes   | yes (`#include`) |
| `EMBEDS`     | yes | n/a  | n/a    | n/a   | n/a |
| `IMPLEMENTS` | yes (best-effort, interface satisfaction is structural in Go) | yes (`implements`) | n/a (duck-typed) | yes (`implements`) | n/a (uses public inheritance) |
| `EXTENDS`    | n/a | yes  | yes    | yes   | yes |

Other relation types (`CALLS`, `RETURNS`, `ACCEPTS`, `DEPENDS_ON`) are deferred to `codekg-graph-retrieval` because they need cross-file resolution to be useful.

### Qualified name conventions

| Language | qualifiedName format |
|----------|---------------------|
| Go       | `<package>.<Type>.<Method>` or `<package>.<Func>` |
| Java     | `<fqn-package>.<Class>[.<Inner>][.<method>]` |
| Python   | `<module-dotted-path>.<Class>.<method>` |
| TS/JS    | `<module-relative-path>::<Class>.<method>` (path-based to handle JS without packages) |
| C++      | `<namespace>::<Class>::<method>` |

These feed into the tier-1 stable ID scheme unchanged.

### Test fixtures

Each language gets a small `testdata/<lang>/` directory with at least: a function/method, a class/struct, an import statement, a deprecated/private symbol. Tests assert entity counts, relation types, and ID stability.

## Risks / Trade-offs

- **Tree-sitter grammar quality varies**, especially for TSX and modern C++. Mitigation: pin grammar versions; document known parse-failure patterns; treat parse failures as non-fatal (file recorded as parse error, counted in summary).
- **Bundle size grows with each grammar** (CGO build). Mitigation: build tags per grammar so users can compile slimmer binaries (`go build -tags codekg_no_cpp`).
- **Python qualified names depend on package layout** (`__init__.py`). Mitigation: use the file's directory chain relative to the nearest `__init__.py` ancestor (or repo root if none).

## Migration Plan

Additive. No schema migration needed (tier-1 schema is already language-tagged). Existing tier-1 databases work unchanged; re-indexing picks up new files.

Rollback: build with `-tags codekg_only_go` to disable the new parsers without removing code.

## Open Questions

- Should TSX and JSX share a parser or be separate? (Default: separate registry entries, shared underlying TS parser with a dialect flag.)
- Do we ship a Kotlin parser in this change or defer? (Default: defer; not in this proposal.)
