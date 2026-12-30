package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"mcpkg/modrinth"
	"mcpkg/mods"
	"mcpkg/profiles"
)

var activeProfile string
var debugMode bool

// Version may be supplied by the release build via -ldflags -X.
var Version = "0.3.0"
var client = modrinth.New()

func Execute() error {
	return newRoot().Execute()
}

func newRoot() *cobra.Command {
	activeProfile, colorMode, debugMode = "", "auto", false
	root := &cobra.Command{
		Use:           "mcpkg",
		Short:         "Manage Minecraft mods with Modrinth",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVarP(&activeProfile, "profile", "p", "", "Select a profile (default or sole profile when omitted)")
	root.PersistentFlags().StringVar(&colorMode, "color", "auto", "Terminal colors: auto, always, never")
	root.PersistentFlags().BoolVarP(&debugMode, "debug", "d", false, "Show additional profile and instance details")
	root.RegisterFlagCompletionFunc("profile", completeProfiles)
	root.RegisterFlagCompletionFunc("color", completeColorModes)
	root.AddCommand(newProfile(), newMod(), newLaunch(), newVersion())
	return root
}

func selectedProfile(positional string) (string, error) {
	if positional != "" && activeProfile != "" && positional != activeProfile {
		return "", fmt.Errorf("profile %q conflicts with --profile %q", positional, activeProfile)
	}
	if positional != "" {
		return profiles.ResolveName(positional)
	}
	return profiles.ResolveName(activeProfile)
}

func resolveProfile(cmd *cobra.Command, positional string) (string, error) {
	name, err := selectedProfile(positional)
	if err == nil || !errors.Is(err, profiles.ErrAmbiguousProfile) || !isInteractive(cmd) {
		return name, err
	}
	names, err := profiles.Names()
	if err != nil {
		return "", err
	}
	index, err := selectOption(cmd, newReader(cmd), "Select profile:", names)
	if err != nil {
		return "", err
	}
	return names[index], nil
}

func loadProfile(cmd *cobra.Command, positional string) (*profiles.Profile, error) {
	name, err := resolveProfile(cmd, positional)
	if err != nil {
		return nil, err
	}
	return profiles.Load(name)
}

func load(cmd *cobra.Command) (*profiles.Profile, error) {
	return loadProfile(cmd, "")
}

func resolve(ctx context.Context, p *profiles.Profile, requests []mods.Request) ([]mods.Planned, error) {
	return mods.Resolve(ctx, client, p, requests)
}

func apply(cmd *cobra.Command, p *profiles.Profile, plan []mods.Planned) error {
	return applyWithOptions(cmd, p, plan, mods.ApplyOptions{})
}

func applyWithOptions(cmd *cobra.Command, p *profiles.Profile, plan []mods.Planned, options mods.ApplyOptions) error {
	out := cmd.OutOrStdout()
	options.Ready = func() error {
		printPlan(out, p, plan)
		return nil
	}
	err := mods.ApplyWithOptions(cmd.Context(), p, plan, options)
	if errors.Is(err, mods.ErrNoChanges) {
		newDisplay(cmd).note("Already up to date")
		return nil
	}
	if err != nil {
		return err
	}
	newDisplay(cmd).success("Applied changes")
	return nil
}

func printPlan(out io.Writer, p *profiles.Profile, plan []mods.Planned) {
	view := newDisplayForWriter(out)
	view.heading("Changes / " + p.Name)
	changes := 0
	for _, entry := range plan {
		if mods.HasChanges(p, []mods.Planned{entry}) {
			changes++
		}
	}
	if changes == 0 {
		return
	}
	view.columns(24, "PROJECT", "VERSION", "FILE")
	for _, entry := range plan {
		if !mods.HasChanges(p, []mods.Planned{entry}) {
			continue
		}
		if view.rich {
			view.row(24, entry.Slug, entry.Version.VersionNumber, entry.File.Filename)
			continue
		}
		fmt.Fprintf(out, "%s  %s  %s\n", entry.Slug, entry.Version.VersionNumber, entry.File.Filename)
	}
}
