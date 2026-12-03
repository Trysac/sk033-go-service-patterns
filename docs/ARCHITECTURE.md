# Architecture

## Overview

`goservicepatterns` is a deterministic static analyzer for Go service reliability and operational hygiene. It parses source files using the Go standard library (`go/token`, `go/parser`, `go/ast`) without executing user code, reading environment variables, or making network calls.

## Components

- `goservicepatterns.go`: Core library API (`CheckPath`, `CheckSource`, `Rules`, `FormatJSON`, `FormatMarkdown`, `RunCLI`) and AST rule visitors for `SK033-R01` through `SK033-R07`.
- `cmd/go-service-patterns/main.go`: Thin CLI entrypoint delegating to `RunCLI`.
- `skill/go-service-patterns/`: Self-contained Lite skill using POSIX `sh` and `awk` so agents can scan codebases without building the Go binary.
- `pro/go-service-patterns/`: Extended Pro skill pack with detailed refactoring flows, before/after examples, templates, and test cases.

## Determinism & Safety

- Files are sorted lexicographically before analysis.
- Findings are sorted by `(file, line, rule, message)`.
- Map keys in JSON summaries are pre-populated and serialized deterministically.
- Every scanned file is capped at `MaxFileSize` (2 MiB) and directory walks are capped at `MaxFiles` (10,000).
