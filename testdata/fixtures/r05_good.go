package main

import "net/http"

func goodHandlerContext(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_ = ctx
	w.WriteHeader(http.StatusOK)
}
