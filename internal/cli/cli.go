// Package cli wires the command tree: flags, configuration and the commands
// themselves. main only calls Execute.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/tx0tx/template-go/internal/config"
	"github.com/tx0tx/template-go/internal/logging"
)

// Exit codes returned by Execute.
const (
	ExitOK        = 0
	ExitError     = 1
	ExitUsage     = 2
	ExitInterrupt = 130
)

// Streams are the program's standard input and outputs.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// App is what the commands share: the typed configuration and the logger, both
// built once by the root command before any subcommand runs.
type App struct {
	Config  config.Config
	Logger  *slog.Logger
	Streams Streams
}

// flagKeys maps a command-line flag to the configuration key it overrides.
func flagKeys() map[string]string {
	return map[string]string{
		"config":       config.KeyConfigFile,
		"log-level":    "log.level",
		"log-format":   "log.format",
		"max-length":   "slug.max_length",
		"stop-word":    "slug.stop_words",
		"slug-timeout": "slug.timeout",
	}
}

// Execute runs the program with args and returns its exit code. Canceling ctx
// (SIGINT, SIGTERM) stops whatever is running.
func Execute(ctx context.Context, args []string, streams Streams) int {
	cmd := NewRootCmd(&App{ //nolint:contextcheck // cobra hands the context to each RunE via ExecuteContext
		Config: config.Default(), Logger: slog.New(slog.DiscardHandler), Streams: streams})
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(ctx)

	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, context.Canceled):
		return ExitInterrupt
	}

	// stderr is the last resort; the exit code still reports the failure.
	fmt.Fprintf(streams.Err, "%s: %v\n", config.AppName, err) //nolint:errcheck // last resort

	if errors.Is(err, config.ErrInvalid) || errors.Is(err, errUsage) {
		return ExitUsage
	}

	return ExitError
}

// NewRootCmd builds the command tree around app. Its PersistentPreRunE fills
// app.Config and app.Logger from flags, environment and the config file.
func NewRootCmd(app *App) *cobra.Command {
	root := &cobra.Command{
		Use:           config.AppName,
		Short:         "Turn text into URL-safe slugs",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return app.configure(cmd)
		},
	}

	root.SetIn(app.Streams.In)
	root.SetOut(app.Streams.Out)
	root.SetErr(app.Streams.Err)

	flags := root.PersistentFlags()
	flags.String("config", "", "config file (default: "+config.AppName+".yaml in . or the user config directory)")
	flags.String("log-level", config.Default().Log.Level, "log level: debug, info, warn or error")
	flags.String("log-format", config.Default().Log.Format, "log format: text or json")

	root.AddCommand(newVersionCmd(app), newSlugCmd(app))

	return root
}

// configure loads the Config for the command that is about to run.
func (a *App) configure(cmd *cobra.Command) error {
	v := viper.New()

	for name, key := range flagKeys() {
		if flag := cmd.Flags().Lookup(name); flag != nil {
			if err := v.BindPFlag(key, flag); err != nil {
				return fmt.Errorf("bind flag --%s: %w", name, err)
			}
		}
	}

	cfg, err := config.Load(v)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger, err := logging.New(a.Streams.Err, cfg.Log.Level, cfg.Log.Format)
	if err != nil {
		return fmt.Errorf("%w: %w", config.ErrInvalid, err)
	}

	a.Config = cfg
	a.Logger = logger

	return nil
}
