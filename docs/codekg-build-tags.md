# codekg build tags

`codekg` compiles every supported tree-sitter grammar by default. Some
deployments want a smaller binary — typically because they only ever index
one ecosystem, or because a particular tree-sitter grammar is uncomfortably
large.

The following build tags drop one language from the binary. Each tag swaps
the language's parser implementation for a stub that registers no parsers,
so the indexer treats those file extensions as `unsupported`.

| Tag                  | Drops                                        |
|----------------------|----------------------------------------------|
| `codekg_no_java`     | Java parser (`.java`)                        |
| `codekg_no_python`   | Python parser (`.py`)                        |
| `codekg_no_tsjs`     | TypeScript / TSX / JavaScript / JSX parsers  |
| `codekg_no_cpp`      | C++ parser (`.cpp`, `.cc`, `.cxx`, `.h`, `.hh`, `.hpp`) |

Tags can be combined:

```bash
go build -buildvcs=false \
  -tags "codekg_no_java codekg_no_cpp" \
  -o codekg ./cmd/codekg
```

After building, `codekg parsers` reflects the live registry of the binary,
so it is always the source of truth for what the binary can parse.

## Why a stub instead of removing the file?

Each `internal/parser/treesitter/lang_<name>.go` carries
`//go:build !codekg_no_<name>` and pairs with a tiny
`lang_<name>_stub.go` carrying the inverse tag. The stub exposes the same
`<name>Parsers()` symbol returning an empty slice, which keeps
`registered.go` independent of build tags. This pattern keeps the default
build path uncluttered while still letting downstream users opt out.
