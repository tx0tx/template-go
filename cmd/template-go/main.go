// Command template-go prints URL-safe slugs.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/tx0tx/template-go/internal/cli"
)

func main() {
	os.Exit(run())
}

// run is main without os.Exit, so deferred cleanup runs before the process ends.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Execute(ctx, os.Args[1:], cli.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
}
