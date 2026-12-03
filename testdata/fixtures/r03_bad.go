package main

import "net/http"

func badGoroutineHandler(w http.ResponseWriter, r *http.Request) {
	go func() {
		_ = r.URL.Path
	}()
	w.WriteHeader(http.StatusAccepted)
}
