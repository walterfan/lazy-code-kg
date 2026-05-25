## MODIFIED Requirements

### Requirement: Index command reports counts

The system SHALL print a final summary including counts of files scanned, files added, files changed, files removed, entities written, relations written, chunks written, parse errors, and (when `--resolve` is used) unresolved relations and resolved edges.

#### Scenario: Resolve summary includes unresolved counts

- **WHEN** `codekg index <repo> --resolve` completes
- **THEN** the summary line includes `unresolved_relations` and `resolved_relations` counts in addition to the tier-1 counts
