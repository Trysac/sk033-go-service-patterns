package main

import "net/http"

func badClient() {
	client := &http.Client{}
	_ = client
	_, _ = http.DefaultClient.Get("http://example.com")
	_, _ = http.Get("http://example.com")
}
