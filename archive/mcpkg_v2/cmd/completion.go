package cmd

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/profiles"
)

const completionTimeout = 1500 * time.Millisecond

func completeProfiles(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	names, err := profiles.Names()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return prefixed(names, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeInstalled(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	p, err := load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, mod := range p.Mods {
		names = append(names, mod.Slug)
	}
	return prefixed(names, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeBackups(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	name, err := selectedProfile("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	backups, err := profiles.Backups(name)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return prefixed(backups, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeGameVersions(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	versions, err := client.GameVersions(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var values []string
	for _, version := range versions {
		if version.Type == "release" {
			values = append(values, version.Version)
		}
	}
	return prefixed(values, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeProjects(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if len(prefix) < 2 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	projects, err := client.Search(ctx, prefix)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var choices []string
	for _, project := range projects {
		choices = append(choices, project.Slug+"\t"+project.Title)
	}
	return choices, cobra.ShellCompDirectiveNoFileComp
}

func prefixed(values []string, prefix string) []string {
	matches := make([]string, 0, len(values))
	for _, value := range values {
		if strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix)) {
			matches = append(matches, value)
		}
	}
	return matches
}

func completeLaunchers(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return prefixed([]string{"multimc", "prism", "minecraft"}, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeLauncherInstances(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	launcherID, _ := cmd.Flags().GetString("launcher")
	root, _ := cmd.Flags().GetString("launcher-root")
	if launcherID == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var launchers []minecraft.Launcher
	if root != "" {
		absolute, err := minecraft.GameDir(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		launchers = []minecraft.Launcher{{ID: launcherID, Root: absolute}}
	} else {
		launchers = minecraft.DiscoverLaunchers()
	}
	var choices []string
	for _, launcher := range launchers {
		if launcher.ID != launcherID {
			continue
		}
		instances, err := minecraft.ScanInstances(launcher)
		if err != nil {
			continue
		}
		for _, instance := range instances {
			choices = append(choices, instance.Name)
		}
	}
	return prefixed(choices, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeColorModes(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return prefixed([]string{"auto", "always", "never"}, prefix), cobra.ShellCompDirectiveNoFileComp
}
