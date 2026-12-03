package main

import (
	"net/http"
	"time"
)

func goodClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
	}
}
