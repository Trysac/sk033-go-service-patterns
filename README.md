# go-service-patterns

Deterministic static analyzer and agent skill for production Go services: HTTP server and client timeouts, goroutine ownership (`errgroup` / `sync.WaitGroup`), graceful shutdown (`signal.NotifyContext` + `Shutdown`), handler context propagation, and structured logging with `log/slog`.

## Install

```bash
go install github.com/Trysac/sk033-go-service-patterns/cmd/go-service-patterns@latest
```

## Usage

Scan a Go service directory or file in JSON or Markdown format:

```bash
go-service-patterns check ./cmd/api --format md --min-severity low
```

Example output:

```markdown
# Go Service Patterns Report

- Files scanned: 1
- Total findings: 2 (high: 2, med: 0, low: 0)

| Rule | Severity | Location | Message | Fix |
|---|---|---|---|---|
| SK033-R01 | high | main.go:14 | http.Server missing ReadHeaderTimeout or IdleTimeout | Set ReadHeaderTimeout (e.g. 5*time.Second) and IdleTimeout (e.g. 60*time.Second) on &http.Server{}. |
```

Library usage:

```go
import "github.com/Trysac/sk033-go-service-patterns/pkg/goservicepatterns"

src := []byte("package main\nimport \"net/http\"\nfunc main() { _ = &http.Server{Addr: \":8080\"} }\n")
rep, err := goservicepatterns.CheckSource("main.go", src, goservicepatterns.Options{})
if err != nil { panic(err) }
```

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Scan completed with zero findings |
| `1` | Scan completed and detected one or more findings |
| `2` | Usage error, unreadable path, size limit exceeded, or Go syntax error |

See [docs/SECURITY.md](docs/SECURITY.md) for threat model and limits.