## 1. Parser Registry

- [x] 1.1 Define `LanguageParser` and `ParserRegistry` interfaces in `internal/parser`.
- [x] 1.2 Refactor the tier-1 Go parser to implement `LanguageParser` and register itself.
- [x] 1.3 Update `internal/syncer/IndexService` to resolve parsers via the registry; skipped files are counted as `unsupported_language`.
- [x] 1.4 Add `codekg parsers` subcommand that prints registered languages, extensions, and per-language relation guarantees.
- [x] 1.5 Add registry tests: extension lookup, unknown extension, double registration error.

## 2. Java Parser

- [x] 2.1 Add the tree-sitter Java grammar dependency.
- [x] 2.2 Implement entity extraction: class, interface, method, field, package declaration, file.
- [x] 2.3 Compute qualified names as `<fqn-package>.<Class>[.<Inner>][.<method>]`.
- [x] 2.4 Emit `CONTAINS`, `IMPORTS`, `EXTENDS`, `IMPLEMENTS` relations.
- [x] 2.5 Add fixture under `internal/parser/treesitter/testdata/java/` and parser tests including ID stability.

## 3. Python Parser

- [x] 3.1 Add the tree-sitter Python grammar dependency.
- [x] 3.2 Implement entity extraction: module, class, function, method, decorator-aware metadata.
- [x] 3.3 Compute qualified names using the directory chain to the nearest `__init__.py` ancestor (or repo root).
- [x] 3.4 Emit `CONTAINS`, `IMPORTS`, `EXTENDS` relations.
- [x] 3.5 Add fixture and parser tests.

## 4. TypeScript / JavaScript Parser

- [x] 4.1 Add tree-sitter grammars for TS, TSX, JS, JSX.
- [x] 4.2 Implement entity extraction: class, interface, function, method, exported const, type alias.
- [x] 4.3 Compute qualified names as `<repo-relative-module-path>::<Class>.<method>`.
- [x] 4.4 Emit `CONTAINS`, `IMPORTS` (resolve relative + bare specifiers), `EXTENDS`, `IMPLEMENTS` relations.
- [x] 4.5 Add fixtures for `.ts`, `.tsx`, `.js`, `.jsx` and parser tests.

## 5. C++ Parser

- [x] 5.1 Add the tree-sitter C++ grammar dependency.
- [x] 5.2 Implement entity extraction: namespace, class, struct, function, method (declaration + definition correlation), enum.
- [x] 5.3 Compute qualified names as `namespace::Class::method`.
- [x] 5.4 Emit `CONTAINS`, `IMPORTS` (from `#include`), `EXTENDS` (public inheritance) relations.
- [x] 5.5 Add fixture across `.h`/`.cpp` pair and parser tests.

## 6. Documentation and Verification

- [x] 6.1 Update `README.md` supported-languages section.
- [x] 6.2 Update `AGENTS.md` if any new commands or test entry points emerge.
- [x] 6.3 Add build-tag documentation for slim builds (`-tags codekg_no_cpp`, etc.) — see `docs/codekg-build-tags.md`.
- [x] 6.4 Run `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`.
- [x] 6.5 Run `openspec status --change codekg-multi-language-parsers` and confirm apply-ready.
