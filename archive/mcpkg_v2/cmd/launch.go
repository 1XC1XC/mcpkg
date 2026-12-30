package cmd

import (
	"github.com/spf13/cobra"
	"mcpkg/minecraft"
)

func newLaunch() *cobra.Command {
	var retry bool
	command := &cobra.Command{
		Use: "launch -- COMMAND [ARG...]", Short: "Run an explicitly supplied Minecraft launcher command", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return launch(cmd, args, retry)
		},
	}
	command.Flags().BoolVar(&retry, "retry", false, "Retry a failed launcher command once")
	return command
}

func launch(cmd *cobra.Command, args []string, retry bool) error {
	p, err := load()
	if err != nil {
		return err
	}
	err = minecraft.Launch(cmd.Context(), p.GameDir, args)
	if err == nil || !retry {
		return err
	}
	return minecraft.Launch(cmd.Context(), p.GameDir, args)
}
