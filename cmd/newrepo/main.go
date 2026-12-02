// Command newrepo creates tx0tx repositories from the current org standard:
//
//	go run github.com/tx0tx/template-go/cmd/newrepo@latest new my-repo --stack go --public
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/tx0tx/template-go/internal/ghrepo"
	"github.com/tx0tx/template-go/internal/newrepocli"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root := newrepocli.NewRootCmd(newrepocli.Deps{Runner: ghrepo.ExecRunner{}, Out: os.Stdout, Err: os.Stderr})
	if err := root.ExecuteContext(ctx); err != nil {
		// stderr is the last resort; the exit code still reports the failure.
		fmt.Fprintf(os.Stderr, "newrepo: %v\n", err)

		return 1
	}

	return 0
}
