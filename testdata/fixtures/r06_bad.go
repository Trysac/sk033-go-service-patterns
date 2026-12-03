package main

import (
	"fmt"
	"log"
)

func badLogging() {
	log.Printf("starting server")
	fmt.Println("listening")
}
