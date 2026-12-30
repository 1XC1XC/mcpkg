package cli

import (
	"context"
	"github.com/spf13/cobra"
	"os"
	"os/signal"
)

func newUpgrade() *cobra.Command {
	return &cobra.Command{
		Use: "upgrade", Short: "Resolve, install, and update registered mods",
		Args: cobra.NoArgs, RunE: upgrade,
	}
}

func upgrade(cmd *cobra.Command, _ []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if len(p.Registrations) == 0 && len(p.Mods) == 0 {
		newDisplay(cmd).note("No mods in this profile. Add one with 'mcpkg mod add PROJECT'.")
		return nil
	}
	view := newDisplay(cmd)
	defer view.endSection()
	return executeRequests(cmd, p, nil, changeOptions{upgrade: true})
}

// Restore normal terminal interrupt handling before reading a confirmation.
func interruptibleUpgrade(cmd *cobra.Command) func() {
	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt)
	cmd.SetContext(ctx)
	return func() { stop(); cmd.SetContext(parent) }
}
