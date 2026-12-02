package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	// feature:connect:begin
	"github.com/tx0tx/template-go/gen/example/v1/examplev1connect"
	"github.com/tx0tx/template-go/internal/example"
	// feature:connect:end
	"github.com/tx0tx/template-go/internal/server"
	"github.com/tx0tx/template-go/internal/telemetry"
	"github.com/tx0tx/template-go/internal/version"
)

// telemetryFlushTimeout bounds how long exporters get to flush on the way out.
const telemetryFlushTimeout = 5 * time.Second

func newServeCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve HTTP until interrupted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return app.runServe(cmd.Context())
		},
	}

	flags := cmd.Flags()
	flags.String("addr", "", "listen address (default :8080)")
	flags.Bool("pprof", false, "serve /debug/pprof")

	bindKey(flags, "addr", "server.addr")
	bindKey(flags, "pprof", "server.pprof")

	return cmd
}

func (a *App) runServe(ctx context.Context) error {
	tel, err := telemetry.New(ctx, &a.Config.Telemetry, version.Get().Version)
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}

	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), telemetryFlushTimeout)
		defer cancel()

		if err := tel.Shutdown(flushCtx); err != nil {
			a.Logger.ErrorContext(ctx, "telemetry shutdown", "error", err)
		}
	}()

	opts := []server.Option{
		server.WithMiddleware(tel.Middleware),
		// feature:connect:begin
		server.WithRoute(examplev1connect.NewItemServiceHandler(example.New())),
		// feature:connect:end
	}

	if err := server.New(&a.Config.Server, a.Logger, opts...).Run(ctx); err != nil {
		return fmt.Errorf("server: %w", err)
	}

	return nil
}
