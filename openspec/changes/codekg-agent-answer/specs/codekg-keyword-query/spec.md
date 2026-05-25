## MODIFIED Requirements

### Requirement: Query command returns ranked retrieval rows

The system SHALL keep `codekg query <text>` as a retrieval command that returns ranked entity rows from keyword, vector, and graph sources merged by RRF. The implementation MAY share the retrieval pipeline with answer-generation commands, but `query` SHALL NOT call the LLM provider.

#### Scenario: Query does not synthesize answers

- **WHEN** `codekg query "what's the entry point"` is run
- **THEN** stdout contains ranked entity rows and source tags rather than a prose answer
