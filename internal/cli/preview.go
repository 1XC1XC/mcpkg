package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func showProjectMetadata(cmd *cobra.Command, view display, p modrinth.Project) {
	for _, field := range [][2]string{{"Status", p.Status}, {"Environment", strings.Join(p.Environment, ", ")}, {"Disclosures", strings.Join(p.DisclosureTypes, ", ")}, {"Categories", strings.Join(p.Categories, ", ")}, {"Additional categories", strings.Join(p.AdditionalCategories, ", ")}, {"Source", p.SourceURL}, {"Issues", p.IssuesURL}, {"Wiki", p.WikiURL}, {"Discord", p.DiscordURL}} {
		if field[1] != "" {
			view.field(field[0], field[1])
		}
	}
	if p.Versions != nil {
		view.field("Published releases", fmt.Sprint(len(p.Versions)))
	}
	for _, link := range p.DonationURLs {
		if link.URL != "" {
			view.field("Donation / "+link.Platform, link.URL)
		}
	}
	if boolFlag(cmd, "debug") {
		view.field("Project ID", p.ID)
	}
}

func showRelease(cmd *cobra.Command, project modrinth.Project, p *profiles.Profile, requested string, body, changelog bool) error {
	v, err := client.Version(cmd.Context(), requested)
	if err == nil && v.ProjectID != project.ID {
		return fmt.Errorf("release %q belongs to another project", requested)
	}
	if err != nil {
		list, listErr := client.Versions(cmd.Context(), project.ID, "", "")
		if listErr != nil {
			return listErr
		}
		v, err = choosePreviewRelease(list, project.ID, requested, p)
		if err != nil {
			return err
		}
	}
	view := newDisplay(cmd)
	view.heading("Release / " + project.Slug)
	if body && project.Body != "" {
		view.field("Full description", project.Body)
	}
	for _, field := range [][2]string{{"Title", v.Name}, {"Version", v.VersionNumber}, {"Type", v.VersionType}, {"Published", shortDate(v.DatePublished)}, {"Status", v.Status}, {"Minecraft", strings.Join(v.GameVersions, ", ")}, {"Loaders", strings.Join(v.Loaders, ", ")}} {
		if field[1] != "" {
			view.field(field[0], field[1])
		}
	}
	if v.Downloads != nil {
		view.field("Release downloads", formatCount(*v.Downloads))
	}
	if v.Featured {
		view.field("Featured", "Yes")
	}
	if p != nil {
		view.field("Profile compatibility", string(v.Assess(p.MinecraftVersion, p.Loader))+" (Modrinth metadata)")
	}
	view.field("Modrinth", "https://modrinth.com/mod/"+project.Slug+"/version/"+v.ID)
	for _, file := range v.Files {
		label := file.Filename
		if file.Primary {
			label += " (primary)"
		}
		view.field("File", fmt.Sprintf("%s, %s bytes", label, formatCount(file.Size)))
		if boolFlag(cmd, "debug") {
			view.field("SHA-512", file.Hashes["sha512"])
			view.field("SHA-1", file.Hashes["sha1"])
		}
	}
	names := dependencyNames(cmd, v.Dependencies)
	for _, dep := range v.Dependencies {
		view.field("Dependency / "+dep.Type, dependencyLabel(dep, names))
	}
	if len(v.Dependencies) == 0 {
		view.field("Dependencies", "None declared by Modrinth")
	}
	if changelog {
		if v.Changelog != "" {
			view.field("Changelog", v.Changelog)
		} else if v.ChangelogURL != "" {
			view.field("Changelog", v.ChangelogURL)
		} else {
			view.field("Changelog", "Unavailable")
		}
	}
	if boolFlag(cmd, "debug") {
		view.field("Release ID", v.ID)
	}
	return nil
}

func dependencyNames(cmd *cobra.Command, deps []modrinth.Dependency) map[string]string {
	ids := []string{}
	seen := map[string]bool{}
	for _, dep := range deps {
		if dep.ProjectID != "" && !seen[dep.ProjectID] {
			ids = append(ids, dep.ProjectID)
			seen[dep.ProjectID] = true
		}
	}
	names := map[string]string{}
	for start := 0; start < len(ids); start += 50 {
		projects, err := client.Projects(cmd.Context(), ids[start:min(start+50, len(ids))])
		if err != nil {
			continue
		}
		for _, p := range projects {
			names[p.ID] = p.Slug
		}
	}
	return names
}

func dependencyLabel(dep modrinth.Dependency, names map[string]string) string {
	label := dep.ProjectID
	if names[label] != "" {
		label = names[label]
	}
	if dep.VersionID != "" {
		if label != "" {
			label += " @ "
		}
		label += dep.VersionID
	}
	if label == "" {
		label = dep.FileName
	}
	if label == "" {
		label = "Unidentified"
	}
	return label
}

func choosePreviewRelease(list []modrinth.Version, projectID, requested string, p *profiles.Profile) (modrinth.Version, error) {
	var matches, exact, compatible []modrinth.Version
	for _, v := range list {
		if v.ProjectID != projectID {
			continue
		}
		if v.ID == requested {
			return v, nil
		}
		if modrinth.MatchesRelease(v.VersionNumber, requested) {
			matches = append(matches, v)
			if v.VersionNumber == requested {
				exact = append(exact, v)
			}
		}
	}
	if len(exact) > 0 {
		matches = exact
	}
	if p != nil && len(matches) > 1 {
		for _, v := range matches {
			if v.Compatible(p.MinecraftVersion, p.Loader) {
				compatible = append(compatible, v)
			}
		}
		if len(compatible) > 0 {
			matches = compatible
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) == 0 {
		return modrinth.Version{}, fmt.Errorf("release %q not found", requested)
	}
	return modrinth.Version{}, fmt.Errorf("release %q is ambiguous; use an exact Modrinth release ID", requested)
}
