package cli

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"mcpkg/internal/minecraft"
	"mcpkg/internal/profiles"
)

const completionTimeout = 1500 * time.Millisecond

func completeProfiles(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	names, err := profiles.Names()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return prefixed(names, prefix), cobra.ShellCompDirectiveNoFileComp
}

func completeInstalled(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	name, err := profiles.ResolveName("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	p, err := profiles.Load(name)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, mod := range p.Registrations {
		names = append(names, mod.Slug)
	}
	if cmd.Name() == "version" {
		for _, mod := range p.Mods {
			if p.RegistrationIndex(mod.ProjectID) < 0 {
				names = append(names, mod.Slug)
			}
		}
	}
	return prefixed(names, prefix), cobra.ShellCompDirectiveNoFileComp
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

func completeProjects(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	project, release, hasVersion := strings.Cut(prefix, "@")
	if hasVersion {
		return completeInlineRelease(cmd, project, release)
	}
	return completeProjectNames(cmd, args, prefix)
}

func completeProjectNames(cmd *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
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
		choices = append(choices, project.Slug+"\t"+singleLine(project.Title))
	}
	return choices, cobra.ShellCompDirectiveNoFileComp
}

func completeInlineRelease(cmd *cobra.Command, name, prefix string) ([]string, cobra.ShellCompDirective) {
	if name == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	game, loader := "", ""
	profileName, err := profiles.ResolveName("")
	if err == nil {
		profile, loadErr := profiles.Load(profileName)
		if loadErr != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		game, loader = profile.MinecraftVersion, profile.Loader
	} else {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	project, err := client.Project(ctx, name)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	versions, err := client.Versions(ctx, project.ID, game, loader)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var choices []string
	for _, version := range versions {
		choices = append(choices, name+"@"+version.VersionNumber)
	}
	return prefixed(choices, name+"@"+prefix), cobra.ShellCompDirectiveNoFileComp
}

func prefixed(values []string, prefix string) []string {
	prefix = strings.ToLower(prefix)
	matches := make([]string, 0, len(values))
	for _, value := range values {
		if strings.HasPrefix(strings.ToLower(value), prefix) {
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

func completeModVersions(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	p, err := profiles.ResolveName("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	profile, err := profiles.Load(p)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	project, err := client.Project(ctx, args[0])
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	versions, err := client.Versions(ctx, project.ID, profile.MinecraftVersion, profile.Loader)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var choices []string
	for _, v := range versions {
		choices = append(choices, v.VersionNumber)
	}
	return prefixed(choices, prefix), cobra.ShellCompDirectiveNoFileComp
}
