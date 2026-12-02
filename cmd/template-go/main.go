// Command template-go prints a URL-safe slug of its arguments.
package main

import (
	"os"

	"github.com/tx0tx/template-go/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
