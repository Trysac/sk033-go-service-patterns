package main

import "net/http"

func badServer() {
	srv := &http.Server{
		Addr: ":8080",
	}
	_ = srv
	_ = http.ListenAndServe(":8080", nil)
}
