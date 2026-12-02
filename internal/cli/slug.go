package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tx0tx/template-go/internal/slug"
)

// errUsage marks a mistake in how the command was invoked.
var errUsage = errors.New("usage error")

func newSlugCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "slug [text...]",
		Short: "Print the slug of the arguments, or of each line of standard input",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runSlug(cmd.Context(), args)
		},
	}

	flags := cmd.Flags()
	flags.Int("max-length", 0, "cut each slug to at most this many bytes (0 means no limit)")
	flags.StringSlice("stop-word", nil, "drop this word from every slug; repeatable")
	flags.Duration("slug-timeout", 0, "stop after this long (0 means no limit)")

	return cmd
}

func (a *App) runSlug(ctx context.Context, args []string) error {
	cfg := a.Config.Slug

	if cfg.Timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}

	opts := []slug.Option{slug.WithMaxLength(cfg.MaxLength), slug.WithStopWords(cfg.StopWords...)}

	a.Logger.DebugContext(ctx, "slugging", "args", len(args), "max_length", cfg.MaxLength)

	if len(args) > 0 {
		if _, err := fmt.Fprintln(a.Streams.Out, slug.Make(strings.Join(args, " "), opts...)); err != nil {
			return fmt.Errorf("write slug: %w", err)
		}

		return nil
	}

	return slugLines(ctx, bufio.NewScanner(a.Streams.In), a.Streams.Out, opts...)
}
