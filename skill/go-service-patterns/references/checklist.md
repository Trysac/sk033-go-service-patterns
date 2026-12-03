# Production Go Service Checklist (SK033-R01 to SK033-R07)

| Rule | Severity | Check | Recommended Fix |
|---|---|---|---|
| `SK033-R01` | High | `http.Server` configures `ReadHeaderTimeout` and `IdleTimeout`; no bare `http.ListenAndServe` | Configure `&http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}` |
| `SK033-R02` | Med | `http.Client` sets a non-zero `Timeout`; no `http.DefaultClient` or `http.Get`/`http.Post` | Use `&http.Client{Timeout: 10 * time.Second}` and `http.NewRequestWithContext` |
| `SK033-R03` | High | Every goroutine has an owner (`errgroup.Group` or `sync.WaitGroup`); no fire-and-forget `go func` | Use `g, ctx := errgroup.WithContext(ctx)` and `g.Go(...)` |
| `SK033-R04` | High | Server lifecycle traps `os.Interrupt`/`syscall.SIGTERM` via `signal.NotifyContext` and calls `srv.Shutdown(ctx)` | Wire `signal.NotifyContext` and call `srv.Shutdown(shutdownCtx)` when context cancels |
| `SK033-R05` | Med | HTTP handlers propagate `r.Context()` instead of calling `context.Background()` or `context.TODO()` | Replace `context.Background()` inside handlers with `r.Context()` |
| `SK033-R06` | Low | Service logs use structured `log/slog` instead of `log.Print*` or `fmt.Print*` | Replace with `slog.InfoContext(ctx, "msg", "key", val)` |
| `SK033-R07` | Med | `errgroup.Group` is created with `errgroup.WithContext(ctx)` | Replace `var g errgroup.Group` with `g, ctx := errgroup.WithContext(ctx)` |
