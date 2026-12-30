package cmd

import (
	"errors"

	"github.com/spf13/cobra"
	"mcpkg/mods"
)

func newUpdate() *cobra.Command {
	return &cobra.Command{
		ValidArgsFunction: completeInstalled,
		Use:               "update [PROJECT]", Aliases: []string{"upgrade"},
		Short: "Update one mod or all tracked mods", Args: cobra.MaximumNArgs(1), RunE: update,
	}
}

func update(cmd *cobra.Command, args []string) error {
	p, err := load()
	if err != nil {
		return err
	}
	var requests []mods.Request
	if len(args) > 0 {
		index := p.Index(args[0])
		if index < 0 {
			return errors.New("mod is not tracked; use add")
		}
		requests = append(requests, mods.Request{Project: p.Mods[index].ProjectID})
	} else {
		for _, item := range p.Mods {
			requests = append(requests, mods.Request{Project: item.ProjectID})
		}
	}
	plan, err := resolve(cmd.Context(), p, requests)
	if err != nil {
		return err
	}
	return apply(cmd, p, plan)
}
