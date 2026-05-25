## ADDED Requirements

### Requirement: Parser registry selects parsers by extension

The system SHALL provide a `ParserRegistry` that returns the correct `LanguageParser` for a given file path based on registered extensions, and SHALL skip files for which no parser is registered.

#### Scenario: Java file selects the Java parser

- **WHEN** the registry is asked for a parser for `src/main/java/Foo.java`
- **THEN** it returns the Java parser

#### Scenario: Unknown extension is skipped

- **WHEN** the registry is asked for a parser for `notes.txt`
- **THEN** it returns no parser and the index workflow does not parse the file

### Requirement: Java parser emits class, interface, method, and field entities

The system SHALL parse `.java` files into entities for classes, interfaces, methods, fields, and the file itself, with `CONTAINS` and `IMPORTS` relations.

#### Scenario: Class with method is parsed

- **WHEN** a Java file declares `public class Service { public void start() {} }`
- **THEN** the parser emits a class entity `Service`, a method entity `Service.start`, and a `CONTAINS` relation from the file to the class and from the class to the method

### Requirement: Python parser emits module, class, function, and method entities

The system SHALL parse `.py` files into entities for the module, classes, functions, and methods, with `CONTAINS` and `IMPORTS` relations and Python-style dotted qualified names.

#### Scenario: Module dotted path

- **WHEN** a file at `pkg/sub/mod.py` defines `def helper(): ...`
- **THEN** the function's qualified name is `pkg.sub.mod.helper`

### Requirement: TypeScript parser handles .ts, .tsx, .js, .jsx

The system SHALL register one parser surface that handles `.ts`, `.tsx`, `.js`, and `.jsx` files using the appropriate tree-sitter dialect, and emit entities for classes, interfaces, functions, methods, and exports.

#### Scenario: TSX class is parsed

- **WHEN** a `.tsx` file declares `export class Button extends React.Component { render() { return null; } }`
- **THEN** the parser emits class and method entities and an `EXTENDS` relation from `Button` to `React.Component`

### Requirement: C++ parser emits namespace, class, function, and method entities

The system SHALL parse `.cpp`, `.cc`, `.cxx`, `.hpp`, `.h`, and `.hh` files into entities for namespaces, classes, structs, functions, and methods, with `CONTAINS` and `#include`-derived `IMPORTS` relations and `::`-separated qualified names.

#### Scenario: Namespace-qualified method

- **WHEN** a header declares `namespace net { class Server { void start(); }; }` and the implementation file defines `void net::Server::start() {}`
- **THEN** the parser emits a method entity with qualified name `net::Server::start`

### Requirement: Parsers report supported languages and relations

The system SHALL expose, via the registry and via a `codekg parsers` CLI subcommand, the list of supported languages and the relation types each parser emits.

#### Scenario: Parsers command lists matrix

- **WHEN** a user runs `codekg parsers`
- **THEN** the CLI prints a table with one row per language and columns indicating which of `CONTAINS`, `IMPORTS`, `EXTENDS`, `IMPLEMENTS`, `EMBEDS` that language emits
