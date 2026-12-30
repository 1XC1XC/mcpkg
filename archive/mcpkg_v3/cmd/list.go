package cmd

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

func newList() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List tracked mods", Args: cobra.NoArgs, RunE: list,
	}
}

func list(cmd *cobra.Command, _ []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	sort.Slice(p.Mods, func(i, j int) bool { return p.Mods[i].Slug < p.Mods[j].Slug })
	view := newDisplay(cmd)
	view.heading("Mods / " + p.Name)
	view.columns(24, "PROJECT", "VERSION", "VERSION ID")
	if len(p.Mods) == 0 && view.rich {
		view.note("No tracked mods. Use mcpkg add PROJECT")
	}
	for _, item := range p.Mods {
		if view.rich {
			view.row(24, item.Slug, item.Version, item.VersionID)
			continue
		}
		fmt.Fprintf(view.out, "%-27s %-18s %s\n", item.Slug, item.Version, item.VersionID)
	}
	return nil
}
