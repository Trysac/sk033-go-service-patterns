# Use Standard Library go/ast for Deterministic Static Analysis of Go Service Patterns

Status: accepted (generated, pending human review)

## Context

Engineers and coding agents need a fast, zero-dependency, deterministic static analyzer to detect operational anti-patterns in Go services (missing HTTP timeouts, unowned goroutines, missing graceful shutdown, broken context propagation, unstructured logging, and errgroup misuse) without executing user code or accessing the network.

## Decision

Implement the analyzer using Go's standard library go/token, go/parser, and go/ast packages with deterministic file and finding ordering, paired with a standalone POSIX sh/awk scanner for the Lite skill.

## Consequences

The CLI builds with zero external dependencies, runs deterministically across platforms, enforces strict file size limits, and provides both JSON and Markdown reports with stable exit codes (0, 1, 2).
