package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/mods"
)

func newRemove() *cobra.Command {
	return &cobra.Command{
		ValidArgsFunction: completeInstalled,
		Use:               "remove PROJECT", Short: "Remove a tracked mod", Args: cobra.ExactArgs(1),
		RunE: remove,
	}
}

func remove(cmd *cobra.Command, args []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if _, err := minecraft.InspectProfile(p); err != nil {
		return err
	}
	if err := mods.Remove(p, args[0]); err != nil {
		return err
	}
	newDisplay(cmd).success(fmt.Sprintf("Removed %s", args[0]))
	return nil
}
