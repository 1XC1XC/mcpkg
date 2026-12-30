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

type releaseFlags struct {
	beta       bool
	alpha      bool
	prerelease bool
	all        bool
	allGames   bool
}

func newVersions() *cobra.Command {
	var flags releaseFlags
	command := &cobra.Command{
		Use: "versions NAME", Short: "List compatible Modrinth releases",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeProjects,
		RunE: func(cmd *cobra.Command, args []string) error { return showVersions(cmd, args[0], flags) },
	}
	f := command.Flags()
	f.BoolVar(&flags.beta, "beta", false, "Include beta releases")
	f.BoolVar(&flags.alpha, "alpha", false, "Include alpha releases")
	f.BoolVar(&flags.prerelease, "prerelease", false, "Include beta and alpha releases")
	f.BoolVar(&flags.all, "all", false, "Include all release classifications")
	f.BoolVar(&flags.allGames, "all-games", false, "Include other Minecraft versions and loaders")
	return command
}

func (f releaseFlags) allows(kind string) bool {
	if f.all {
		return true
	}
	switch kind {
	case "release":
		return true
	case "beta":
		return f.beta || f.prerelease
	case "alpha":
		return f.alpha || f.prerelease
	default:
		return false
	}
}

func (f releaseFlags) detailed() bool { return f.all || f.beta || f.alpha || f.prerelease }

func releases(cmd *cobra.Command, name string, allGames bool) ([]modrinth.Version, string, *profiles.Profile, error) {
	p, err := load(cmd)
	if err != nil {
		return nil, "", nil, err
	}
	project, err := client.Project(cmd.Context(), name)
	if err != nil {
		return nil, "", nil, err
	}
	if project.ProjectType != "mod" {
		return nil, "", nil, fmt.Errorf("%q is not a mod", name)
	}
	game, loader := p.MinecraftVersion, p.Loader
	if allGames {
		game, loader = "", ""
	}
	result, err := client.Versions(cmd.Context(), project.ID, game, loader)
	if err != nil {
		return nil, "", nil, err
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].DatePublished > result[j].DatePublished })
	return result, project.ID, p, nil
}

func showVersions(cmd *cobra.Command, name string, flags releaseFlags) error {
	list, projectID, p, err := releases(cmd, name, flags.allGames)
	if err != nil {
		return err
	}
	selected := make([]modrinth.Version, 0, len(list))
	for _, v := range list {
		if flags.allows(v.VersionType) {
			selected = append(selected, v)
		}
	}
	view := newDisplay(cmd)
	view.heading("Versions / " + strings.ToUpper(name))
	if len(selected) == 0 {
		view.note("No matching releases")
		return nil
	}
	width := len("RELEASE")
	for _, v := range selected {
		if len(v.VersionNumber)+3 > width {
			width = len(v.VersionNumber) + 3
		}
	}
	if flags.detailed() {
		view.columns(width, "RELEASE", "TYPE", "PUBLISHED")
	} else {
		view.columns(width, "RELEASE", "PUBLISHED")
	}
	for _, version := range selected {
		marker := ""
		if idx := p.Index(projectID); idx >= 0 && p.Mods[idx].VersionID == version.ID {
			marker = " *"
			if p.Mods[idx].Pinned {
				marker = " [pinned]"
			}
		}
		published := shortDate(version.DatePublished)
		if view.rich {
			if flags.detailed() {
				view.row(width, version.VersionNumber+marker, version.VersionType, published)
			} else {
				view.row(width, version.VersionNumber+marker, published)
			}
			if debugMode {
				view.note("Modrinth ID: " + version.ID)
			}
		} else {
			if flags.detailed() {
				fmt.Fprintf(view.out, "%-*s  %-8s  %s\n", width, version.VersionNumber+marker, version.VersionType, published)
			} else {
				fmt.Fprintf(view.out, "%-*s  %s\n", width, version.VersionNumber+marker, published)
			}
			if debugMode {
				fmt.Fprintf(view.out, "  id: %s\n", version.ID)
			}
		}
	}
	return nil
}

func versionSelection(cmd *cobra.Command, project string) (string, error) {
	if !isInteractive(cmd) {
		return "", errors.New("interactive selection requires a terminal; use NAME@VERSION")
	}
	list, _, p, err := releases(cmd, project, false)
	if err != nil {
		return "", err
	}
	choices := make([]string, 0, len(list))
	selected := make([]modrinth.Version, 0, len(list))
	for _, v := range list {
		if v.Assess(p.MinecraftVersion, p.Loader) != modrinth.Compatible {
			continue
		}
		selected = append(selected, v)
		choices = append(choices, v.VersionNumber+" ("+v.VersionType+")")
	}
	if len(choices) == 0 {
		return "", errors.New("no compatible versions")
	}
	index, err := selectOption(cmd, newReader(cmd), "Select mod version:", choices)
	if err != nil {
		return "", err
	}
	return selected[index].ID, nil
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
	return &cobra.Command{Use: "pin NAME", Short: "Pin the currently installed release", Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return setPin(cmd, args[0], true) }}
}
func newUnpin() *cobra.Command {
	return &cobra.Command{Use: "unpin NAME", Short: "Allow automatic release changes", Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return setPin(cmd, args[0], false) }}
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
	} else {
		newDisplay(cmd).success("Unpinned " + p.Mods[index].Slug)
	}
	return nil
}

func shortDate(date string) string {
	if len(date) >= 10 {
		return date[:10]
	}
	return date
}

// versions is retained as a Go-level helper for tests and internal uses;
// it is not an alias in the public CLI hierarchy.
func versions(cmd *cobra.Command, name string, allGames bool) error {
	return showVersions(cmd, name, releaseFlags{allGames: allGames})
}

// Explicit dependency data remains accessible through the domain package.
var _ = mods.Orphans
