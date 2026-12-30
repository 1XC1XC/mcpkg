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
var client = modrinth.New()

func Execute() error {
	return newRoot().Execute()
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "mcpkg",
		Short:         "Manage Minecraft mods with Modrinth",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVarP(&activeProfile, "profile", "p", "", "Select a profile (default or sole profile when omitted)")
	root.PersistentFlags().StringVar(&colorMode, "color", "auto", "Terminal colors: auto, always, never")
	root.RegisterFlagCompletionFunc("profile", completeProfiles)
	root.RegisterFlagCompletionFunc("color", completeColorModes)
	root.AddCommand(
		newProfile(), newAdd(), newRemove(), newUpdate(), newList(),
		newSearch(), newDiagnose(), newRepair(), newRollback(), newLaunch(),
	)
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

func loadProfile(positional string) (*profiles.Profile, error) {
	name, err := selectedProfile(positional)
	if err != nil {
		return nil, err
	}
	return profiles.Load(name)
}

func load() (*profiles.Profile, error) {
	return loadProfile("")
}

func resolve(ctx context.Context, p *profiles.Profile, requests []mods.Request) ([]mods.Planned, error) {
	return mods.Resolve(ctx, client, p, requests)
}

func apply(cmd *cobra.Command, p *profiles.Profile, plan []mods.Planned) error {
	out := cmd.OutOrStdout()
	printPlan(out, p, plan)
	backup, err := mods.Apply(cmd.Context(), p, plan)
	if errors.Is(err, mods.ErrNoChanges) {
		newDisplay(cmd).note("Already up to date")
		return nil
	}
	if err != nil {
		return err
	}
	newDisplay(cmd).success(fmt.Sprintf("Applied changes; backup %s", backup))
	return nil
}

func printPlan(out io.Writer, p *profiles.Profile, plan []mods.Planned) {
	view := newDisplayForWriter(out)
	view.heading("Planned changes")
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
