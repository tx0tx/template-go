package cli

import "github.com/spf13/cobra"

// subcommands lists the commands under the root command. A repository adds its
// own here.
func subcommands(app *App) []*cobra.Command {
	return []*cobra.Command{newVersionCmd(app), newServeCmd(app)}
}
