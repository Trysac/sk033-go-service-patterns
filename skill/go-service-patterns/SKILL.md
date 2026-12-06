---
name: go-service-patterns
description: "Review and write production Go services: context propagation, errgroup, graceful shutdown, slog, HTTP timeouts. Use when editing Go servers, workers or main.go wiring."
metadata:
  version: "1.0.0"
---

# Go Service Patterns (Lite)

## When to Use

Activate this skill when:
- Reviewing a Go backend service or adding graceful shutdown.
- Creating or editing `main.go` with `http.Server` or background workers.
- Spotting `go func(`, `context.Background()`, or `log.Printf` inside HTTP handlers.
- Propagating cancellation, deadlines, or HTTP client/server timeouts.

## When NOT to use

- Writing or fixing Go tests: use go-test-craft.
- Go dependency risks in go.mod: use go-deps-review.
- Deep concurrency bugs (leaks, races, deadlocks): use concurrency-review.
- Error wrapping and errors.Is/As usage in detail: use error-handling-review.
- Retries and circuit breakers on outbound calls: use resilience-review.

## Agent Workflow

1. Locate entry points and service wiring (`main.go`, HTTP handlers, worker loops).
2. Run `sh skill/go-service-patterns/scripts/scan.sh <path>` and read all findings.
3. Prioritize by severity: shutdown blockers (`SK033-R01`, `SK033-R03`, `SK033-R04`) first, then context/timeout propagation (`SK033-R02`, `SK033-R05`, `SK033-R07`), then structured logging (`SK033-R06`).
4. Propose minimal patches per finding, citing the `SK033-RXX` rule ID from `references/checklist.md`.
5. Apply the patch and run `go test ./...` if permitted by the user.
6. Re-run `sh skill/go-service-patterns/scripts/scan.sh <path>` and confirm the findings disappeared.
7. Summarize resolved items and any remaining risks.

## Running the Scanner without Building the CLI

```sh
sh skill/go-service-patterns/scripts/scan.sh ./path/to/service
```

- Output format: `file:line: RULE message`
- Exit codes: `0` no findings, `1` findings detected, `2` usage or path error.
