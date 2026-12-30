package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
)

var removeAliases = []string{"del", "delete", "rm"}

func newRemove() *cobra.Command {
	return &cobra.Command{
		ValidArgsFunction: completeInstalled,
		Aliases:           removeAliases,
		Use:               "remove PROJECT", Short: "Unregister a mod and remove its installed file", Args: cobra.ExactArgs(1),
		RunE: remove,
	}
}

func remove(cmd *cobra.Command, args []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if err := mods.Unregister(p, args[0]); err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.message(colorFailure, "−", fmt.Sprintf("Removed %s", args[0]))
	view.endSection()
	return nil
}
