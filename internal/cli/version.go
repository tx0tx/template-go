package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/tx0tx/template-go/internal/config"
	"github.com/tx0tx/template-go/internal/version"
)

func newVersionCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		// Reporting the version must work even when the configuration is broken.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(*cobra.Command, []string) error {
			if _, err := fmt.Fprintf(app.Streams.Out, "%s %s\n", config.AppName, version.Get()); err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		},
	}
}
