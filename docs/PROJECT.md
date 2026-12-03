# Project record

## Objective

Review and write production Go services: context propagation, errgroup, graceful shutdown, slog, HTTP timeouts. Use when editing Go servers, workers or main.go wiring.

## Scope

- In scope: Static analysis of Go source code using AST parsing for Go service reliability patterns; CLI tool with JSON/MD output; Lite skill (shell/awk) for agent integration.
- Out of scope: Complete semantic flow analysis or type inference; replacing `golangci-lint`; running Go unit tests; Kubernetes configuration; network-based analysis.

## Effort metrics

| Metric | Value |
|---|---|
| Tokens (input / output) | 741423 / 32193 |
| Hours (human) | pending measurement |
| Cost (USD) | 0.7739 |

## Factory run sk033 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6719 | 28862 | 0 | 0 | 0.6041 |
| 2026-12-03 | fix-1 | google/gemini-3.8-flash | no | 40555 | 1348 | 0 | 108852 | 0.0436 |
| 2026-12-03 | audit | google/gemini-3.8-flash | no | 113556 | 738 | 0 | 465964 | 0.1229 |
| 2026-12-03 | docs | google/gemini-3.1-flash-lite | no | 5777 | 1245 | 0 | 0 | 0.0033 |

Total: $0.7739. Prices: vertex line, as measured by its adapter. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).
