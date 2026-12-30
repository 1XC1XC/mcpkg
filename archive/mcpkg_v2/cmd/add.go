package cmd

import (
	"github.com/spf13/cobra"
	"mcpkg/mods"
)

func newAdd() *cobra.Command {
	var version string
	command := &cobra.Command{
		Use: "add PROJECT", Short: "Install a mod and its required dependencies", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return add(cmd, args[0], version)
		},
	}
	command.Flags().StringVar(&version, "version", "", "Pin an exact version ID or version number")
	command.ValidArgsFunction = completeProjects
	return command
}

func add(cmd *cobra.Command, project, version string) error {
	p, err := load()
	if err != nil {
		return err
	}
	plan, err := resolve(cmd.Context(), p, []mods.Request{{Project: project, Version: version}})
	if err != nil {
		return err
	}
	return apply(cmd, p, plan)
}
