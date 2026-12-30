package cmd

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/modrinth"
	"mcpkg/mods"
	"mcpkg/profiles"
)

func newVersions() *cobra.Command {
	var all bool
	command := &cobra.Command{
		Use: "versions PROJECT", Short: "List Modrinth releases available for a mod",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeProjects,
		RunE: func(cmd *cobra.Command, args []string) error { return versions(cmd, args[0], all) },
	}
	command.Flags().BoolVar(&all, "all", false, "Include versions for other Minecraft versions and loaders")
	return command
}

func releases(cmd *cobra.Command, project string, all bool) ([]modrinth.Version, string, *profiles.Profile, error) {
	p, err := load(cmd)
	if err != nil {
		return nil, "", nil, err
	}
	info, err := client.Project(cmd.Context(), project)
	if err != nil {
		return nil, "", nil, err
	}
	if info.ProjectType != "mod" {
		return nil, "", nil, fmt.Errorf("%q is not a mod", project)
	}
	game, loader := p.MinecraftVersion, p.Loader
	if all {
		game, loader = "", ""
	}
	list, err := client.Versions(cmd.Context(), info.ID, game, loader)
	if err != nil {
		return nil, "", nil, err
	}
	return list, info.ID, p, nil
}

func versions(cmd *cobra.Command, project string, all bool) error {
	list, id, p, err := releases(cmd, project, all)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Versions / " + project)
	view.columns(24, "RELEASE", "TYPE", "PUBLISHED", "VERSION ID")
	for _, version := range list {
		marker := ""
		if idx := p.Index(id); idx >= 0 && p.Mods[idx].VersionID == version.ID {
			marker = " [installed]"
		}
		if view.rich {
			view.row(24, version.VersionNumber+marker, version.VersionType, shortDate(version.DatePublished), version.ID)
		}
		if !view.rich {
			fmt.Fprintf(view.out, "%s\t%s\t%s\t%s%s\n", version.VersionNumber, version.VersionType, shortDate(version.DatePublished), version.ID, marker)
		}
	}
	if len(list) == 0 {
		view.note("No matching releases")
	}
	return nil
}

func versionSelection(cmd *cobra.Command, project string) (string, error) {
	if !isInteractive(cmd) {
		return "", errors.New("interactive version selection requires a terminal; specify PROJECT@VERSION or --version")
	}
	versions, _, _, err := releases(cmd, project, false)
	if err != nil {
		return "", err
	}
	var choices []string
	for _, version := range versions {
		choices = append(choices, version.VersionNumber+" ("+version.ID+")")
	}
	index, err := selectOption(cmd, newReader(cmd), "Select mod version:", choices)
	if err != nil {
		return "", err
	}
	// Map display index directly to Modrinth release, preserving duplicate labels.
	return versions[index].ID, nil
}

func splitProjectVersion(value string) (project, version string, err error) {
	parts := strings.SplitN(value, "@", 2)
	if parts[0] == "" {
		return "", "", errors.New("mod project is required")
	}
	if len(parts) == 2 {
		if parts[1] == "" {
			return "", "", errors.New("mod release after @ cannot be empty")
		}
		return parts[0], parts[1], nil
	}
	return value, "", nil
}

func newPin() *cobra.Command {
	return &cobra.Command{
		Use: "pin PROJECT", Short: "Keep the currently installed mod release fixed",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return setPin(cmd, args[0], true) },
	}
}

func newUnpin() *cobra.Command {
	return &cobra.Command{
		Use: "unpin PROJECT", Short: "Allow the resolver to change a mod release",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return setPin(cmd, args[0], false) },
	}
}

func setPin(cmd *cobra.Command, name string, pin bool) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	index := p.Index(name)
	if index < 0 {
		return fmt.Errorf("mod %q is not tracked", name)
	}
	if p.Mods[index].Pinned == pin {
		return nil
	}
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	p.Mods[index].Pinned = pin
	if err := profiles.Save(p); err != nil {
		return err
	}
	if pin {
		newDisplay(cmd).success(fmt.Sprintf("Pinned %s to %s", p.Mods[index].Slug, p.Mods[index].Version))
	}
	if !pin {
		newDisplay(cmd).success(fmt.Sprintf("Unpinned %s", p.Mods[index].Slug))
	}
	return nil
}

func newDowngrade() *cobra.Command {
	return &cobra.Command{
		Use: "downgrade PROJECT", Short: "Select an older eligible Modrinth release",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: downgrade,
	}
}

func downgrade(cmd *cobra.Command, args []string) error {
	list, id, p, err := releases(cmd, args[0], false)
	if err != nil {
		return err
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].DatePublished == "" || list[j].DatePublished == "" {
			return false
		}
		return list[i].DatePublished > list[j].DatePublished
	})
	index := p.Index(id)
	if index < 0 {
		return errors.New("mod is not tracked; use add")
	}
	if p.Mods[index].Pinned {
		return errors.New("mod is pinned; unpin before downgrading")
	}
	current := -1
	for i, release := range list {
		if release.ID == p.Mods[index].VersionID {
			current = i
			break
		}
	}
	if current < 0 {
		return errors.New("installed release is absent from the compatible release list; use add PROJECT@VERSION")
	}
	if current+1 >= len(list) {
		return errors.New("no older eligible release is listed")
	}
	chosen := list[current+1]
	return executeRequests(cmd, p, []mods.Request{{Project: id, Version: chosen.ID}}, nil)
}

func newDependencies() *cobra.Command {
	return &cobra.Command{
		Use: "dependencies", Aliases: []string{"deps"}, Short: "Display managed Modrinth dependency relationships",
		Args: cobra.NoArgs, RunE: showDependencies,
	}
}

func showDependencies(cmd *cobra.Command, _ []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Dependencies / " + p.Name)
	for _, mod := range p.Mods {
		state := "explicit"
		if mod.Automatic {
			state = "automatic"
		}
		if mod.Pinned {
			state += ", pinned"
		}
		view.note(fmt.Sprintf("%s %s [%s]", mod.Slug, mod.Version, state))
		for _, dependency := range mod.Dependencies {
			name := dependency.ProjectID
			if name == "" {
				name = dependency.VersionID
			}
			expected := "any release"
			if dependency.VersionID != "" {
				expected = dependency.VersionID
			}
			view.note(fmt.Sprintf("  %s: %s (%s)", dependency.Type, name, expected))
		}
		for _, dependency := range mod.FabricRequirements {
			view.note(fmt.Sprintf("  Fabric %s: %s %s", dependency.Type, dependency.ModID, strings.Join(dependency.Predicates, " or ")))
		}
	}
	for _, orphan := range mods.Orphans(p) {
		view.caution("Orphaned automatic dependency: " + orphan.Slug)
	}
	return nil
}

func shortDate(date string) string {
	if len(date) >= 10 {
		return date[:10]
	}
	return date
}
