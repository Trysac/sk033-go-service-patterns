package main

import "log/slog"

func goodLogging() {
	slog.Info("starting server", "port", 8080)
}
