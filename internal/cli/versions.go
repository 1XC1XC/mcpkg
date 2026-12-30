package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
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
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeProjectNames,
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
	game, loader := "", ""
	if !allGames {
		game, loader = p.MinecraftVersion, p.Loader
	}
	result, projectID, err := projectReleases(cmd, name, game, loader)
	return result, projectID, p, err
}

func projectReleases(cmd *cobra.Command, name, game, loader string) ([]modrinth.Version, string, error) {
	progress(cmd, "Fetching Modrinth releases…")
	project, err := client.Project(cmd.Context(), name)
	if err != nil {
		return nil, "", err
	}
	if project.ProjectType != "mod" {
		return nil, "", fmt.Errorf("%q is not a mod", name)
	}
	result, err := client.Versions(cmd.Context(), project.ID, game, loader)
	if err != nil {
		return nil, "", err
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].DatePublished > result[j].DatePublished })
	return result, project.ID, nil
}

func showVersions(cmd *cobra.Command, name string, flags releaseFlags) error {
	list, projectID, p, err := releases(cmd, name, flags.allGames)
	if err != nil {
		return err
	}
	selected := make([]modrinth.Version, 0, len(list))
	for _, v := range list {
		if flags.allows(v.VersionType) && (flags.allGames || v.Compatible(p.MinecraftVersion, p.Loader)) {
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
		marker := installedMarker(p, projectID, version.ID)
		label := version.VersionNumber + marker
		published := shortDate(version.DatePublished)
		if flags.detailed() {
			view.tableRow(width, label, version.VersionType, published)
		} else {
			view.tableRow(width, label, published)
		}
		if boolFlag(cmd, "debug") {
			view.note("Modrinth ID: " + version.ID)
		}
	}
	return nil
}

func installedMarker(p *profiles.Profile, projectID, versionID string) string {
	if p == nil {
		return ""
	}
	index := p.Index(projectID)
	if index < 0 || p.Mods[index].VersionID != versionID {
		return ""
	}
	if idx := p.RegistrationIndex(projectID); idx >= 0 && p.Registrations[idx].VersionID == versionID {
		return " [pinned]"
	}
	return " *"
}

func versionSelection(cmd *cobra.Command, p *profiles.Profile, project string) (string, error) {
	list, _, err := projectReleases(cmd, project, p.MinecraftVersion, p.Loader)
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
	return &cobra.Command{Use: "pin PROJECT [VERSION]", Short: "Constrain a registered mod to an exact release", Args: cobra.RangeArgs(1, 2), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error {
			version := ""
			if len(args) == 2 {
				version = args[1]
			}
			return setPin(cmd, args[0], version, true)
		}}
}

func newUnpin() *cobra.Command {
	return &cobra.Command{Use: "unpin PROJECT", Short: "Clear the release constraint", Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return setPin(cmd, args[0], "", false) }}
}

func setPin(cmd *cobra.Command, name, version string, pin bool) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	index := p.RegistrationIndex(name)
	if index < 0 {
		return fmt.Errorf("mod %q is not registered; run 'mcpkg mod add %s'", name, name)
	}
	entry := &p.Registrations[index]
	if pin {
		version, err = pinRelease(cmd, p, entry, version)
		if err != nil {
			return err
		}
	}
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	if !pin {
		entry.PinLabel = ""
		entry.PinChannel = ""
	}
	entry.VersionID = version
	installed := p.Index(entry.ProjectID)
	matchesInstalled := installed >= 0 && p.Mods[installed].VersionID == version
	if installed >= 0 {
		p.Mods[installed].Pinned = pin && matchesInstalled
	}
	if err := profiles.Save(p); err != nil {
		return err
	}
	view := newDisplay(cmd)
	switch {
	case !pin:
		view.success("Unpinned " + entry.Slug)
	case matchesInstalled:
		view.message(colorAccent, "📍", fmt.Sprintf("Pinned %s at %s", entry.Slug, p.Mods[installed].Version))
	default:
		view.message(colorAccent, "📍", "Pinned "+entry.Slug+" at "+entry.PinLabel)
	}
	view.endSection()
	return nil
}

func pinRelease(cmd *cobra.Command, p *profiles.Profile, entry *profiles.Registration, version string) (string, error) {
	if version != "" {
		selected, err := lookupRegistration(cmd, p, entry.ProjectID, version)
		if err == nil {
			entry.PinLabel = selected.PinLabel
			entry.PinChannel = selected.PinChannel
			entry.ApprovedRelease = selected.ApprovedRelease
		}
		return selected.VersionID, err
	}
	if entry.VersionID != "" {
		return entry.VersionID, nil
	}
	if index := p.Index(entry.ProjectID); index >= 0 {
		return p.Mods[index].VersionID, nil
	}
	return "", errors.New("no installed release; specify VERSION")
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
