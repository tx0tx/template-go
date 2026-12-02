package main_test

import (
	"context"
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/tx0tx/template-go/internal/cli"
)

// TestMain makes the program available to the scripts as a command.
func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"template-go": func() {
			os.Exit(cli.Execute(context.Background(), os.Args[1:], cli.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
		},
	})
}

// TestScripts runs every testdata/script/*.txtar end to end: arguments,
// standard input and output, environment, files and exit codes.
func TestScripts(t *testing.T) {
	t.Parallel()

	testscript.Run(t, testscript.Params{Dir: "testdata/script"})
}
