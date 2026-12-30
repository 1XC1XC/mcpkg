package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/profiles"
)

func newRollback() *cobra.Command {
	var listing bool
	command := &cobra.Command{
		Use: "rollback [BACKUP_ID]", Short: "Restore a previous mods snapshot", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return rollback(cmd, args, listing)
		},
	}
	command.Flags().BoolVar(&listing, "list", false, "List available backup IDs")
	command.ValidArgsFunction = completeBackups
	return command
}

func rollback(cmd *cobra.Command, args []string, listing bool) error {
	name, err := selectedProfile("")
	if err != nil {
		return err
	}
	backups, err := profiles.Backups(name)
	if err != nil {
		return err
	}
	if listing {
		view := newDisplay(cmd)
		view.heading("Backups / " + name)
		for _, id := range backups {
			view.note(id)
		}
		return nil
	}
	if len(backups) == 0 {
		return errors.New("no backups available")
	}
	backup := backups[0]
	if len(args) > 0 {
		backup = args[0]
	}
	p, err := load()
	if err != nil {
		return err
	}
	if _, err := profiles.Snapshot(p); err != nil {
		return err
	}
	if err := profiles.Restore(p.Name, backup); err != nil {
		return err
	}
	newDisplay(cmd).success(fmt.Sprintf("Restored %s", backup))
	return nil
}
