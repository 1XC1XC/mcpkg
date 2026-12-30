package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/internal/minecraft"
	"mcpkg/internal/profiles"
)

func removeProfile() *cobra.Command {
	return &cobra.Command{Use: "remove NAME", Aliases: removeAliases, Short: "Unregister a profile without deleting Minecraft data", Args: cobra.ExactArgs(1), ValidArgsFunction: completeProfiles, RunE: func(cmd *cobra.Command, args []string) error {
		name, err := profiles.ResolveName(args[0])
		if err != nil {
			return err
		}
		if err := profiles.Remove(name); err != nil {
			return err
		}
		newDisplay(cmd).message(colorFailure, "−", fmt.Sprintf("Removed profile %s (Minecraft files preserved)", name))
		return nil
	}}
}

func renameProfile() *cobra.Command {
	return &cobra.Command{Use: "rename OLD NEW", Short: "Rename a profile while preserving its managed configuration", Args: cobra.ExactArgs(2), ValidArgsFunction: func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completeProfiles(cmd, args, prefix)
	}, RunE: func(cmd *cobra.Command, args []string) error {
		if err := profiles.Rename(args[0], args[1]); err != nil {
			return err
		}
		newDisplay(cmd).success(fmt.Sprintf("Renamed profile %s to %s", args[0], args[1]))
		return nil
	}}
}

func refreshProfile() *cobra.Command {
	return &cobra.Command{Use: "refresh [NAME]", Short: "Refresh Fabric Loader metadata from the registered instance", Args: cobra.MaximumNArgs(1), ValidArgsFunction: completeProfiles, RunE: func(cmd *cobra.Command, args []string) error {
		name := ""
		if len(args) > 0 {
			name = args[0]
		}
		name, err := profiles.ResolveName(name)
		if err != nil {
			return err
		}
		p, changed, err := minecraft.RefreshProfile(name)
		if err != nil {
			return err
		}
		view := newDisplay(cmd)
		if !changed {
			view.note("Profile metadata already current")
			return nil
		}
		view.success(fmt.Sprintf("Refreshed %s (Fabric %s); Minecraft and mods unchanged", p.Name, p.LoaderVersion))
		return nil
	}}
}
