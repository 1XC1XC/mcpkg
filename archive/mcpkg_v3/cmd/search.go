package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newSearch() *cobra.Command {
	return &cobra.Command{
		Use: "search QUERY...", Short: "Search for mods on Modrinth", Args: cobra.MinimumNArgs(1), RunE: search,
	}
}

func search(cmd *cobra.Command, args []string) error {
	projects, err := client.Search(cmd.Context(), strings.Join(args, " "))
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Modrinth search")
	view.columns(28, "PROJECT", "TITLE")
	if len(projects) == 0 && view.rich {
		view.note("No results")
	}
	for _, project := range projects {
		if view.rich {
			view.row(28, project.Slug, project.Title)
			continue
		}
		fmt.Fprintf(view.out, "%-28s %s\n", project.Slug, project.Title)
	}
	return nil
}
