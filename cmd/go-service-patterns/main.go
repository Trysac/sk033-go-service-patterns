// Command go-service-patterns scans Go source trees for production service anti-patterns.
package main

import (
	"os"

	"github.com/Trysac/sk033-go-service-patterns"
)

func main() {
	os.Exit(goservicepatterns.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
