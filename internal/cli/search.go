package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
)

func newSearch() *cobra.Command {
	opts := modrinth.SearchOptions{}
	var compatible, details, plain bool
	command := &cobra.Command{
		Use:               "search QUERY...",
		Short:             "Search and browse mods on Modrinth",
		Long:              "Search Modrinth. Supported terminals open a keyboard browser for results and release compatibility. Use --plain for a single page.",
		Example:           "  mcpkg mod search sodium --compatible\n  mcpkg mod search optimization --plain --sort downloads",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			request := opts
			request.Query = strings.TrimSpace(strings.Join(args, " "))
			if request.Query == "" {
				return usageError(cmd, "search query cannot be blank")
			}
			if err := request.Validate(); err != nil {
				return usageError(cmd, "%s", err)
			}
			return runSearch(cmd, request, compatible, details, plain)
		},
	}
	flags := command.Flags()
	flags.BoolVar(&compatible, "compatible", false, "Filter project-level game version and loader facets for the selected profile")
	flags.BoolVar(&details, "details", false, "Print one page with descriptions, counts and categories")
	flags.BoolVar(&plain, "plain", false, "Print one page with plain formatting")
	flags.StringVar(&opts.Category, "category", "", "Filter by Modrinth category")
	flags.StringVar(&opts.Sort, "sort", "relevance", "Sort by "+strings.Join(modrinth.SearchSorts(), ", "))
	flags.IntVar(&opts.Limit, "limit", 5, "Results per page (1–100)")
	flags.IntVar(&opts.Offset, "offset", 0, "Skip this many results")
	command.RegisterFlagCompletionFunc("sort", func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		return prefixed(modrinth.SearchSorts(), prefix), cobra.ShellCompDirectiveNoFileComp
	})
	return command
}

func runSearch(cmd *cobra.Command, request modrinth.SearchOptions, compatible, details, plain bool) error {
	profile, err := load(cmd)
	if err != nil {
		return err
	}
	if compatible {
		request.Game, request.Loader = profile.MinecraftVersion, profile.Loader
	}
	if !details && !plain {
		opened, err := browseSearch(cmd, request, profile)
		if opened {
			return err
		}
	}
	view := newDisplay(cmd)
	if plain {
		view = display{out: view.out}
	} else {
		progress(cmd, "Searching Modrinth…")
	}
	result, err := client.SearchWithOptions(cmd.Context(), request)
	if err != nil {
		return err
	}
	printSearch(view, result, details)
	return nil
}

func printSearch(view display, result modrinth.SearchResult, details bool) {
	view.heading("Modrinth search")
	if len(result.Hits) == 0 {
		message := "No results. Try a broader query or fewer filters."
		if result.TotalHits > 0 {
			message = "No results at this offset. Use a smaller --offset."
		}
		if !view.rich {
			message = "No results"
		}
		view.note(message)
		view.endSection()
		return
	}
	view.columns(28, "PROJECT", "TITLE")
	for _, project := range result.Hits {
		view.tableRow(28, project.Slug, project.Title)
		if details {
			for _, field := range searchHitFields(project) {
				view.field(field[0], field[1])
			}
		}
	}
	if result.TotalHits > 0 {
		view.note(searchRange(result))
	}
	view.endSection()
}

func searchHitFields(hit modrinth.SearchHit) [][2]string {
	fields := [][2]string{
		{"Description", hit.Description},
		{"Author", hit.Author},
		{"Downloads", searchCount(hit.Downloads)},
		{"Followers", searchCount(hit.Follows)},
		{"License", hit.License},
		{"Updated", shortDate(hit.Updated)},
		{"Environment", strings.Join(hit.Environment, ", ")},
		{"Categories", strings.Join(hit.Categories, ", ")},
	}
	present := fields[:0]
	for _, field := range fields {
		if field[1] != "" {
			present = append(present, field)
		}
	}
	return present
}

func searchCount(count *int64) string {
	if count == nil {
		return ""
	}
	return formatCount(*count)
}

func searchRange(result modrinth.SearchResult) string {
	return fmt.Sprintf("Showing %d–%d of %d results", result.Offset+1, result.Offset+len(result.Hits), result.TotalHits)
}
