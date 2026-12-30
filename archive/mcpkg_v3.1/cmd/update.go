package cmd

import (
	"errors"

	"github.com/spf13/cobra"
	"mcpkg/mods"
)

func newUpdate() *cobra.Command {
	return &cobra.Command{
		ValidArgsFunction: completeInstalled,
		Use:               "update [PROJECT]",
		Short:             "Update one mod or all tracked mods", Args: cobra.MaximumNArgs(1), RunE: update,
	}
}

func update(cmd *cobra.Command, args []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if len(p.Mods) == 0 && len(args) == 0 {
		newDisplay(cmd).note("No managed mods to update")
		return nil
	}
	var requests []mods.Request
	if len(args) > 0 {
		index := p.Index(args[0])
		if index < 0 {
			return errors.New("mod is not tracked; use add")
		}
		if p.Mods[index].Pinned {
			return errors.New("mod is pinned; unpin before updating")
		}
		requests = append(requests, mods.Request{Project: p.Mods[index].ProjectID})
	} else {
		for _, item := range p.Mods {
			if item.Pinned {
				continue
			}
			requests = append(requests, mods.Request{Project: item.ProjectID})
		}
	}
	return executeRequests(cmd, p, requests, nil)
}
