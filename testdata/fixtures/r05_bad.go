package main

import (
	"context"
	"net/http"
)

func badHandlerContext(w http.ResponseWriter, r *http.Request) {
	ctx := context.Background()
	_ = ctx
	w.WriteHeader(http.StatusOK)
}
