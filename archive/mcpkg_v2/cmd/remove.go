package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"mcpkg/profiles"
)

func newRemove() *cobra.Command {
	return &cobra.Command{
		ValidArgsFunction: completeInstalled,
		Use:               "remove PROJECT", Short: "Remove a tracked mod", Args: cobra.ExactArgs(1),
		RunE: remove,
	}
}

func remove(cmd *cobra.Command, args []string) error {
	p, err := load()
	if err != nil {
		return err
	}
	index := p.Index(args[0])
	if index < 0 {
		return fmt.Errorf("mod %q is not tracked", args[0])
	}
	backup, err := profiles.Snapshot(p)
	if err != nil {
		return err
	}
	target := filepath.Join(p.ModDir(), p.Mods[index].Filename)
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	p.Mods = append(p.Mods[:index], p.Mods[index+1:]...)
	if err := profiles.Save(p); err != nil {
		return profiles.Recover(p.Name, backup, err)
	}
	newDisplay(cmd).success(fmt.Sprintf("Removed %s; backup %s", args[0], backup))
	return nil
}
