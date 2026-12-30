package cli

import (
	"errors"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func newRepair() *cobra.Command {
	return &cobra.Command{
		Use: "repair", Short: "Restore missing or changed managed mod files at their recorded releases",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := load(cmd)
			if err != nil {
				return err
			}
			return repair(cmd, newDisplay(cmd), p)
		},
	}
}

func repair(cmd *cobra.Command, view display, p *profiles.Profile) error {
	defer view.endSection()
	progress(cmd, "Checking managed mod files…")
	plan, err := mods.RepairPlan(cmd.Context(), client, p)
	if err != nil {
		return err
	}
	if len(plan) > 0 {
		progress(cmd, "Staging replacements…")
	}
	err = mods.ApplyWithOptions(cmd.Context(), p, plan, mods.ApplyOptions{
		Ready: func() error {
			printPlan(view, p, plan, false)
			return nil
		},
	})
	if errors.Is(err, mods.ErrNoChanges) {
		view.note("Managed mod files already match the profile")
		return nil
	}
	if err == nil {
		view.success("Restored managed mod files")
	}
	return err
}
