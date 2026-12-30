package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func newShowMod() *cobra.Command {
	var body, changelog bool
	command := &cobra.Command{Use: "show NAME[@VERSION]", Short: "Show Modrinth project information and local installation status",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeProjects,
		RunE: func(cmd *cobra.Command, args []string) error { return showModDetails(cmd, args[0], body, changelog) }}
	command.Flags().BoolVar(&body, "body", false, "Show full project description")
	command.Flags().BoolVar(&changelog, "changelog", false, "Show selected release changelog (requires NAME@VERSION)")
	return command
}

func showModDetails(cmd *cobra.Command, input string, body, changelog bool) error {
	name, requested, err := splitProjectVersion(input)
	if err != nil {
		return err
	}
	if changelog && requested == "" {
		return fmt.Errorf("--changelog requires NAME@VERSION")
	}
	p, err := load(cmd)
	if err != nil {
		return err
	}
	progress(cmd, "Fetching Modrinth project details…")
	project, err := client.Project(cmd.Context(), name)
	if err != nil {
		return err
	}
	if project.ProjectType != "mod" {
		return fmt.Errorf("%q is not a mod", name)
	}
	if requested != "" {
		return showRelease(cmd, project, p, requested, body, changelog)
	}
	view := newDisplay(cmd)
	view.heading("Mod / " + strings.ToUpper(project.Slug))
	view.field("Title", project.Title)
	if project.Description != "" {
		view.field("Description", project.Description)
	}
	if project.Downloads != nil {
		view.field("Downloads", formatCount(*project.Downloads))
	} else {
		view.field("Downloads", "Unavailable")
	}
	if project.Followers != nil {
		view.field("Followers", formatCount(*project.Followers))
	} else {
		view.field("Followers", "Unavailable")
	}
	if project.Published != "" {
		view.field("Published", shortDate(project.Published))
	}
	if project.Updated != "" {
		view.field("Updated", shortDate(project.Updated))
	}
	if project.License.ID != "" {
		view.field("License", project.License.ID)
	}
	if project.ClientSide != "" {
		view.field("Client", project.ClientSide)
	}
	if project.ServerSide != "" {
		view.field("Server", project.ServerSide)
	}
	if len(project.Loaders) > 0 {
		view.field("Loaders", strings.Join(project.Loaders, ", "))
	}
	if len(project.GameVersions) > 0 {
		view.field("Minecraft versions", strings.Join(project.GameVersions, ", "))
	}
	view.field("Modrinth", "https://modrinth.com/mod/"+project.Slug)
	showProjectMetadata(cmd, view, project)
	if body && project.Body != "" {
		view.field("Full description", project.Body)
	}
	members, err := client.ProjectMembers(cmd.Context(), project.ID)
	if err == nil {
		var names []string
		for _, m := range members {
			if (m.Accepted != nil && !*m.Accepted) || m.User.Username == "" {
				continue
			}
			name := m.User.Username
			if m.Role != "" {
				name += " (" + m.Role + ")"
			}
			names = append(names, name)
		}
		if len(names) > 0 {
			view.field("Maintainers", strings.Join(names, ", "))
		}
	} else if boolFlag(cmd, "debug") {
		view.caution("Maintainers unavailable: " + err.Error())
	}
	view.field("Profile", p.Name)
	if p.RegistrationIndex(project.ID) >= 0 && p.Index(project.ID) < 0 {
		view.field("Status", "Pending install")
	}
	list, err := mods.Inventory(p)
	if err != nil {
		return err
	}
	found := false
	for _, item := range list {
		if item.Managed == nil {
			if strings.EqualFold(item.Fabric.ID, project.Slug) {
				found = true
				view.field("Installed", item.Fabric.Version)
				view.field("Status", item.Status+" (unmanaged Fabric identity)")
			}
			continue
		}
		if item.Managed.ProjectID != project.ID {
			continue
		}
		found = true
		if item.Status == "managed" {
			view.field("Installed", item.Managed.Version)
		} else {
			view.field("Installed", item.Fabric.Version)
		}
		_, status := localModState(p, item, view.rich)
		view.field("Status", status)
		if version := p.Constraint(item.Managed.ProjectID); version != "" {
			view.field("Pinned", version)
		} else {
			view.field("Pinned", "No")
		}
		break
	}
	if !found {
		view.field("Installed", "No matching local JAR identified")
	}
	showLatestRelease(cmd, view, p, project.ID)
	return nil
}

func showLatestRelease(cmd *cobra.Command, view display, p *profiles.Profile, projectID string) {
	versions, err := client.Versions(cmd.Context(), projectID, p.MinecraftVersion, p.Loader)
	if err != nil {
		if boolFlag(cmd, "debug") {
			view.caution("Releases unavailable: " + err.Error())
		}
		return
	}
	preferred, found := modrinth.PreferredVersion(versions, projectID, p.MinecraftVersion, p.Loader)
	if !found {
		view.field("Compatible releases", "No downloadable release listed")
		return
	}
	channel := preferred.VersionType
	if channel == "release" {
		channel = "stable"
	}
	view.field("Preferred release", preferred.VersionNumber+" ("+channel+")")
}

func formatCount(count int64) string {
	negative := ""
	if count < 0 {
		negative = "-"
		count = -count
	}
	value := fmt.Sprintf("%d", count)
	for i := len(value) - 3; i > 0; i -= 3 {
		value = value[:i] + "," + value[i:]
	}
	return negative + value
}
