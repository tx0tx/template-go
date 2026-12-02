package cli

import (
	"context"
	"fmt"
	"io"

	"golang.org/x/sync/errgroup"

	"github.com/tx0tx/template-go/internal/slug"
)

// lineSource is the part of *bufio.Scanner that slugLines needs. It is declared
// here, where it is used, so tests can supply their own.
type lineSource interface {
	Scan() bool
	Text() string
	Err() error
}

// slugLines writes the slug of every line of src to out, in order. A reader
// goroutine feeds a writer goroutine; both stop as soon as ctx is canceled or
// either fails. (A read already blocked on the input returns when the input
// does; the reader never sends after ctx is done.)
func slugLines(ctx context.Context, src lineSource, out io.Writer, opts ...slug.Option) error {
	group, ctx := errgroup.WithContext(ctx)
	lines := make(chan string)

	group.Go(func() error { return readLines(ctx, src, lines) })
	group.Go(func() error { return writeSlugs(ctx, lines, out, opts) })

	if err := group.Wait(); err != nil {
		return fmt.Errorf("slug lines: %w", err)
	}

	return nil
}

// readLines sends each line of src to lines, then closes lines.
func readLines(ctx context.Context, src lineSource, lines chan<- string) error {
	defer close(lines)

	for src.Scan() {
		select {
		case lines <- src.Text():
		case <-ctx.Done():
			return fmt.Errorf("read lines: %w", context.Cause(ctx))
		}
	}

	if err := src.Err(); err != nil {
		return fmt.Errorf("read lines: %w", err)
	}

	return nil
}

// writeSlugs writes the slug of each line received until lines is closed.
func writeSlugs(ctx context.Context, lines <-chan string, out io.Writer, opts []slug.Option) error {
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("write slugs: %w", context.Cause(ctx))
		case line, ok := <-lines:
			if !ok {
				return nil
			}

			if _, err := fmt.Fprintln(out, slug.Make(line, opts...)); err != nil {
				return fmt.Errorf("write slugs: %w", err)
			}
		}
	}
}
