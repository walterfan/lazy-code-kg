## Why

Tier-1 (`codekg-cli-foundation`) ships with Go-only parsing. To make `codekg` useful on real polyglot projects, this change extends the `CodeParser` interface with tree-sitter implementations for Java, Python, TypeScript/JavaScript, and C++, behind the same parser registry so the index workflow doesn't need to know about new languages.

## What Changes

- Add a `ParserRegistry` that selects the right `LanguageParser` by file extension and exposes `SupportedLanguages()` to the CLI.
- Implement four new tree-sitter parsers: Java, Python, TypeScript (with a JSX/TSX dialect), and C++.
- Define per-language entity-kind and relation-type guarantees (some languages support more relations than others).
- Extend the stable ID scheme with language-specific `qualifiedName` rules (e.g., Java FQN, Python dotted path, TS module path, C++ namespace::Class::method).
- Add per-language fixture repos under `internal/parser/treesitter/testdata/<lang>/` and parser tests.
- Update `codekg --languages` (or `codekg parsers`) to print the supported language matrix with the relations each parser emits.

## Capabilities

### New Capabilities

- `repository-multi-language-parsing` — Java, Python, TS/JS, and C++ parsers behind the unified `LanguageParser` interface and a `ParserRegistry`.

### Modified Capabilities

- `repository-go-parsing` — Modified to live behind `ParserRegistry` rather than as the sole implementation; no behavior change for Go inputs.
- `cli-codekg-foundation` — Modified to add a `parsers` subcommand listing supported languages and per-language relation guarantees.

## Impact

- Affected code: `internal/parser/treesitter/` (new sub-packages per language), `internal/parser/registry.go`, `cmd/codekg/parsers.go`.
- New dependencies: tree-sitter grammars for Java, Python, TS, TSX, C++.
- Performance: indexing a polyglot repo will be slower than Go-only; the index workflow already reports per-language counts so users can see the breakdown.
- No new network calls, no new privacy surface.
