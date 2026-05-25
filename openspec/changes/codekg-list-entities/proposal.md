## Why

Users need a quick way to inspect what `codekg init` or `codekg update` indexed without guessing search terms. A top-level `codekg list` command should show the entity inventory and the source path for each entity.

## What Changes

- Add `codekg list` as a read-only CLI command.
- List entities from the selected database in stable path/line order.
- Include each entity's kind, qualified name or name, and related source path.
- Support JSON output for scripting and `--repo`, `--repo-path`, `--kind`, and `--limit` filters.

## Impact

- Affected code: `cmd/codekg/cli`, `internal/store`, `internal/store/sqlite`.
- No schema changes.
- No network access.
