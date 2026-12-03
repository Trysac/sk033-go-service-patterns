# Testing Strategy

## Tiers

1. **Per-Rule Fixture Tests (`TestFixturesPositiveAndNegativePerRule`)**: Uses `testdata/fixtures` to iterate through all rules (SK033-R01 to SK033-R07). Validates that negative fixtures (correct code) produce no alerts and positive fixtures (incorrect code) trigger the expected findings.
2. **Ficha Acceptance Scenarios**: Validates key lifecycle scenarios: server wiring without timeouts, handlers spawning unowned goroutines, usage of context, and syntax error handling.
3. **Determinism Tests**: Executes the scanner multiple times on identical inputs to ensure output (JSON/Markdown) is byte-identical across runs.
4. **CLI Coverage**: Tests exercise all flags (`--format`, `--min-severity`), exit code logic, and file system error paths.