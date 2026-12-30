package cli

import (
	"context"
	"errors"
	"fmt"
	"github.com/rivo/uniseg"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
	"mcpkg/internal/release"
)

// Version may be supplied by the release build via -ldflags -X.
var Version = release.Version
var client = modrinth.New()

func Execute(ctx context.Context) error {
	root := newRoot()
	prepareCommands(root)
	cmd, err := root.ExecuteContextC(ctx)
	if err != nil && cmd != nil {
		view := errorDisplay(cmd)
		if view.rich {
			return fmt.Errorf("%s %w\n", view.paint(colorFailure, "✕"), err)
		}
	}
	return err
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "mcpkg",
		Short: "Manage Minecraft mods with Modrinth",
		Example: "  mcpkg profile create\n" +
			"  mcpkg profile select\n" +
			"  mcpkg mod search sodium --compatible\n" +
			"  mcpkg mod add sodium\n" +
			"  mcpkg mod upgrade",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          subcommandArgs,
		RunE:          showHelp,
		Version:       Version,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			switch stringFlag(cmd, "color") {
			case "auto", "always", "never":
				return nil
			default:
				return usageError(cmd, "--color must be auto, always, or never")
			}
		},
	}
	// Aliases are accepted for dispatch only.
	const aliasSection = "{{if gt (len .Aliases) 0}}\n\nAliases:\n  {{.NameAndAliases}}{{end}}"
	root.SetUsageTemplate(strings.Replace(root.UsageTemplate(), aliasSection, "", 1))
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")
	root.PersistentFlags().String("color", "auto", "Terminal colors: auto, always, never")
	root.PersistentFlags().BoolP("debug", "d", false, "Show additional profile and instance details")
	root.PersistentFlags().Bool("accept-prerelease", false, "Allow selected alpha and beta releases in non-interactive operations")
	root.PersistentFlags().Bool("no-input", false, "Disable interactive prompts")
	root.RegisterFlagCompletionFunc("color", completeColorModes)
	root.AddCommand(newProfile(), newMod(), newLaunch(), newRelaunch(), newVersion())
	return root
}

func prepareCommands(root *cobra.Command) {
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	for _, child := range root.Commands() {
		if child.Name() == "completion" {
			child.Args = subcommandArgs
			child.Run = nil
			child.RunE = showHelp
		}
	}
	configureHelp(root)
}

func configureHelp(cmd *cobra.Command) {
	cmd.SuggestionsMinimumDistance = 2
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return usageError(cmd, "%s", err)
	})
	if validate := cmd.Args; validate != nil {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if err := validate(cmd, args); err != nil {
				return usageError(cmd, "%s\nUsage: %s", err, strings.TrimSpace(cmd.UseLine()))
			}
			return nil
		}
	}
	for _, child := range cmd.Commands() {
		configureHelp(child)
	}
}

func usageError(cmd *cobra.Command, format string, args ...any) error {
	return fmt.Errorf("%s\nSee '%s --help'.", fmt.Sprintf(format, args...), cmd.CommandPath())
}

func stringFlag(cmd *cobra.Command, name string) string {
	value, _ := cmd.Flags().GetString(name)
	return value
}

func boolFlag(cmd *cobra.Command, name string) bool {
	value, _ := cmd.Flags().GetBool(name)
	return value
}

func commandGroup(name, summary string) *cobra.Command {
	return &cobra.Command{
		Use: name, Short: summary, Args: subcommandArgs, RunE: showHelp,
	}
}

func showHelp(cmd *cobra.Command, _ []string) error {
	return cmd.Help()
}

func subcommandArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	message := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		message += fmt.Sprintf(". Did you mean %q?", suggestions[0])
	}
	return errors.New(message)
}

func loadProfile(cmd *cobra.Command, positional string) (*profiles.Profile, error) {
	name, err := profiles.ResolveName(positional)
	if err != nil {
		return nil, err
	}
	return profiles.Load(name)
}

func load(cmd *cobra.Command) (*profiles.Profile, error) {
	return loadProfile(cmd, "")
}

func applyWithOptions(cmd *cobra.Command, view display, p *profiles.Profile, plan []mods.Planned, options mods.ApplyOptions) error {
	type action struct{ color, marker, verb, name, label string }
	var actions []action
	options.Ready = func() error {
		for _, entry := range plan {
			if !mods.HasChanges(p, []mods.Planned{entry}) {
				continue
			}
			color, marker, verb := colorSuccess, "✓", "Installed"
			if i := p.Index(entry.ProjectID); i >= 0 && p.Mods[i].VersionID != entry.Version.ID {
				color, marker, verb = colorAccent, "⬆", "Upgraded"
			}
			label := entry.Version.VersionNumber
			label = releaseLabel(view, label, entry.Version.VersionType)
			if marker == "⬆" {
				label = transition(view, p.Mods[p.Index(entry.ProjectID)], entry.Version)
			}
			actions = append(actions, action{color, marker, verb, singleLine(entry.Slug), label})
		}
		if options.Reconcile {
			for _, entry := range mods.ObsoleteMods(p, plan) {
				actions = append(actions, action{colorFailure, "−", "Removed", singleLine(entry.Slug), ""})
			}
		}
		return nil
	}
	err := mods.ApplyWithOptions(cmd.Context(), p, plan, options)
	if errors.Is(err, mods.ErrNoChanges) {
		view.note("Already up to date")
		view.endSection()
		return nil
	}
	if err != nil {
		return err
	}
	width := 0
	for _, a := range actions {
		width = max(width, uniseg.StringWidth(a.name))
	}
	if view.rich && len(actions) > 0 {
		fmt.Fprintln(view.out)
	}
	for _, a := range actions {
		if view.rich {
			row := strings.TrimRight(padCells(a.name, width)+"  "+a.label, " ")
			fmt.Fprintf(view.out, "  %s  %s\n", view.paint(a.color, a.marker), row)
			continue
		}
		view.message(a.color, a.marker, strings.TrimSpace(a.verb+" "+a.name+" "+a.label))
	}
	view.endSection()
	return nil
}

func printPlan(view display, p *profiles.Profile, plan []mods.Planned, reconcile bool) {
	view.heading("Changes / " + p.Name)
	view.columns(24, "PROJECT", "VERSION", "FILE")
	for _, entry := range plan {
		if mods.HasChanges(p, []mods.Planned{entry}) {
			label := entry.Version.VersionNumber
			if entry.Version.VersionType == "alpha" || entry.Version.VersionType == "beta" {
				label += " (" + entry.Version.VersionType + ")"
			}
			view.tableRow(24, entry.Slug, label, entry.File.Filename)
		}
	}
	if reconcile {
		for _, entry := range mods.ObsoleteMods(p, plan) {
			view.tableRow(24, entry.Slug, "remove", entry.Filename)
		}
	}
}

func progress(cmd *cobra.Command, message string) {
	if isInteractive(cmd) {
		errorDisplay(cmd).note(message)
	}
}
