## Context

The existing CLI can index (`init`/`update`) and search (`query`), but it does not expose a simple inventory view of persisted entities. The SQLite store already persists all entity fields needed by the command.

## Decision

Add a top-level `list` command rather than overloading `query` with an empty search. The command is read-only and uses the same `resolveDBPath` behavior as `query` and `graph`.

The store gets a small `ListEntities` method with optional filters:

- `repoID`
- entity kinds
- `limit`

Rows are ordered by `repo_id`, `rel_path`, `start_line`, `kind`, and `name` so repeated runs are stable and easy to scan.

## Output

Default table output prints:

```text
<kind>  <qualified-name-or-name>  <path>:<start>-<end>
```

`--json` returns the full persisted `model.CodeEntity` records.

## Non-Goals

- No pagination cursor.
- No repository deletion or repository metadata listing.
- No schema or ranking changes.
