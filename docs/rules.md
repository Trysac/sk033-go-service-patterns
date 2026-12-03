# Rule Reference (SK033-R01 to SK033-R07)

## SK033-R01 — `http.Server` without `ReadHeaderTimeout` / `IdleTimeout`

- **Severity**: `high`
- **What it detects**: Composite literals `&http.Server{...}` missing `ReadHeaderTimeout` (or `ReadTimeout`) and `IdleTimeout`, or direct calls to `http.ListenAndServe` / `http.ListenAndServeTLS`.
- **Why it matters**: Default Go HTTP servers have no timeouts, leaving the process vulnerable to Slowloris header exhaustion and leaked keep-alive sockets.
- **Fix**: Instantiate `&http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, ...}`.
- **Heuristic caveat**: Inspects composite literal fields in the same AST node; timeouts assigned later via struct field mutation (`srv.IdleTimeout = ...`) are not tracked.

## SK033-R02 — `http.Client` without `Timeout` or use of `http.DefaultClient`

- **Severity**: `med`
- **What it detects**: `&http.Client{}` composite literals without a non-zero `Timeout` field, references to `http.DefaultClient`, and package-level helpers (`http.Get`, `http.Post`, `http.PostForm`, `http.Head`).
- **Why it matters**: `http.DefaultClient` and zero-value `http.Client` have `Timeout: 0`, allowing a stalled upstream to block goroutines forever.
- **Fix**: Construct `&http.Client{Timeout: 10 * time.Second}` and pass request contexts via `http.NewRequestWithContext`.
- **Heuristic caveat**: Custom round-trippers with per-request deadlines but no client `Timeout` field will still trigger unless `Timeout` is set on `http.Client`.

## SK033-R03 — Unowned `go func` without `WaitGroup` or `errgroup`

- **Severity**: `high`
- **What it detects**: `go func(...) { ... }()` or `go worker()` statements in functions that do not coordinate lifecycle via `sync.WaitGroup`.
- **Why it matters**: Fire-and-forget goroutines outlive request scopes and cannot be drained during graceful shutdown, causing data races and truncated writes.
- **Fix**: Replace raw `go func` with `g, ctx := errgroup.WithContext(ctx); g.Go(...)` or track completion with `sync.WaitGroup`.
- **Heuristic caveat**: Checks the enclosing function and goroutine body for `WaitGroup` usage; custom worker pools encapsulating `WaitGroup` in another file may require refactoring to `errgroup`.

## SK033-R04 — Server started without `signal.NotifyContext` and `Shutdown`

- **Severity**: `high`
- **What it detects**: Files that start an HTTP server (`ListenAndServe`, `ListenAndServeTLS`, `Serve`, `ServeTLS`) without configuring OS signal handling (`signal.NotifyContext` / `signal.Notify`) and calling `srv.Shutdown(ctx)`.
- **Why it matters**: Without signal trapping and `Shutdown`, `SIGTERM` kills the process immediately and drops in-flight HTTP requests.
- **Fix**: Trap `os.Interrupt` and `syscall.SIGTERM` with `signal.NotifyContext` and call `srv.Shutdown(shutdownCtx)` with a bounded deadline.
- **Heuristic caveat**: Evaluates lifecycle wiring per file; if `ListenAndServe` and `Shutdown` live in separate files, consolidate server lifecycle in one coordinator.

## SK033-R05 — `context.Background()` inside HTTP handler

- **Severity**: `med`
- **What it detects**: Calls to `context.Background()` or `context.TODO()` inside functions with an `(http.ResponseWriter, *http.Request)` handler signature.
- **Why it matters**: Creating a root context inside a handler ignores client disconnects and upstream request timeouts.
- **Fix**: Use `ctx := r.Context()` and derive child timeouts with `context.WithTimeout(r.Context(), ...)`.
- **Heuristic caveat**: Matches standard `net/http` handler signatures; custom framework handlers without `*http.Request` are not matched.

## SK033-R06 — `log` / `fmt.Print*` instead of `slog`

- **Severity**: `low`
- **What it detects**: Calls to `log.Print*`, `log.Fatal*`, `log.Panic*`, and `fmt.Print`, `fmt.Printf`, `fmt.Println`.
- **Why it matters**: Unstructured log lines lack severity levels, request correlation attributes, and JSON formatting needed by log aggregators.
- **Fix**: Use `log/slog` (`slog.InfoContext`, `slog.ErrorContext`) with structured attributes.
- **Heuristic caveat**: Flags CLI stdout printing via `fmt.Print*`; use `io.WriteString(os.Stdout, ...)` or `fmt.Fprintln` when writing intentional CLI output.

## SK033-R07 — `errgroup.Group` without `errgroup.WithContext`

- **Severity**: `med`
- **What it detects**: Direct instantiation of `errgroup.Group` (`var g errgroup.Group` or `&errgroup.Group{}`) in a file that does not call `errgroup.WithContext`.
- **Why it matters**: A bare `errgroup.Group` collects the first error but does not cancel sibling tasks when one fails.
- **Fix**: Use `g, ctx := errgroup.WithContext(parentCtx)` and pass `ctx` to every task.
- **Heuristic caveat**: Intentional fan-out where sibling tasks must continue after an error should still bound execution with a parent context.
