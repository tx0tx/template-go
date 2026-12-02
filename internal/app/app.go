package app

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tx0tx/template-go/internal/slug"
)

// Exit codes returned by Run.
const (
	exitOK    = 0
	exitUsage = 2
)

// ErrNoInput is returned when Run gets no text to slugify.
var ErrNoInput = errors.New("no input")

// Run slugifies the words in args and writes the result and a newline to
// stdout. It reports problems on stderr and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if err := run(args, stdout); err != nil {
		// stderr is the last resort; the exit code still reports the failure.
		fmt.Fprintf(stderr, "template-go: %v\nusage: template-go <text>...\n", err) //nolint:errcheck // last resort

		return exitUsage
	}

	return exitOK
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return ErrNoInput
	}

	if _, err := fmt.Fprintln(stdout, slug.Make(strings.Join(args, " "))); err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}
