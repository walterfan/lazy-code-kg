## ADDED Requirements

### Requirement: Graph command renders a subgraph for an entity

The system SHALL provide `codekg graph --entity <id-or-name> [--hops N] [--rel TYPE,...] [--direction both|outgoing|incoming] [--json]` that prints the subgraph reachable from the given entity within the constraints.

#### Scenario: Hop limit applied

- **WHEN** `codekg graph --entity Service.Start --hops 1` is run
- **THEN** the output includes only the seed and its direct neighbors

#### Scenario: JSON output

- **WHEN** `--json` is passed
- **THEN** stdout is a single JSON object with `nodes` and `edges` arrays

### Requirement: Graph command disambiguates ambiguous names

The system SHALL print candidate entities and exit with a non-zero status when `--entity` resolves to more than one entity by name.

#### Scenario: Multiple matches

- **WHEN** `--entity Start` matches three entities
- **THEN** the CLI prints the three candidates' IDs and qualified names and exits with status 2 (disambiguation required)
