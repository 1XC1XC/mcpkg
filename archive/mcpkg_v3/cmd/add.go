package cmd

import (
	"errors"
	"github.com/spf13/cobra"
	"mcpkg/mods"
)

func newAdd() *cobra.Command {
	var version string
	var selectVersion bool
	command := &cobra.Command{
		Use: "add PROJECT", Short: "Install a mod and its required dependencies", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, inline, err := splitProjectVersion(args[0])
			if err != nil {
				return err
			}
			if inline != "" && version != "" && inline != version {
				return errors.New("conflicting version selections")
			}
			if inline != "" {
				version = inline
			}
			if selectVersion {
				if version != "" {
					return errors.New("--select conflicts with an explicit version")
				}
				version, err = versionSelection(cmd, project)
				if err != nil {
					return err
				}
			}
			return add(cmd, project, version)
		},
	}
	command.Flags().StringVar(&version, "version", "", "Select an exact Modrinth release ID or version number")
	command.Flags().BoolVar(&selectVersion, "select", false, "Interactively choose a compatible release")
	command.RegisterFlagCompletionFunc("version", completeModVersions)
	command.ValidArgsFunction = completeProjects
	return command
}

func add(cmd *cobra.Command, project, version string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	return executeRequests(cmd, p, []mods.Request{{Project: project, Version: version}}, nil)
}
