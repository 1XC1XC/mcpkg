package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/modrinth"
	"mcpkg/mods"
)

func newShowMod() *cobra.Command {
	return &cobra.Command{Use: "show NAME", Short: "Show Modrinth project information and local installation status",
		Args: cobra.ExactArgs(1), ValidArgsFunction: completeProjects,
		RunE: func(cmd *cobra.Command, args []string) error { return showMod(cmd, args[0]) }}
}

func showMod(cmd *cobra.Command, name string) error {
	project, err := client.Project(cmd.Context(), name)
	if err != nil {
		return err
	}
	if project.ProjectType != "mod" {
		return fmt.Errorf("%q is not a mod", name)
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
	members, err := client.ProjectMembers(cmd.Context(), project.ID)
	if err == nil {
		var names []string
		for _, m := range members {
			if m.Accepted && m.User.Username != "" {
				names = append(names, m.User.Username)
			}
		}
		if len(names) > 0 {
			view.field("Maintainers", strings.Join(names, ", "))
		}
	} else if debugMode {
		view.caution("Maintainers unavailable: " + err.Error())
	}
	p, err := load(cmd)
	if err != nil {
		if activeProfile != "" {
			return err
		}
		if debugMode {
			view.caution("Profile unavailable: " + err.Error())
		}
		return nil
	}
	view.field("Profile", p.Name)
	list, err := mods.Inventory(p)
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.Managed == nil {
			if strings.EqualFold(item.Fabric.ID, project.Slug) {
				view.field("Installed", item.Fabric.Version)
				view.field("Status", item.Status+" (unmanaged Fabric identity)")
			}
			continue
		}
		if item.Managed.ProjectID != project.ID {
			continue
		}
		if item.Status == "managed" {
			view.field("Installed", item.Managed.Version)
		} else {
			view.field("Installed", item.Fabric.Version)
		}
		view.field("Status", item.Status)
		if item.Managed.Pinned {
			view.field("Pinned", "Yes")
		} else {
			view.field("Pinned", "No")
		}
		break
	}
	versions, err := client.Versions(cmd.Context(), project.ID, p.MinecraftVersion, p.Loader)
	if err == nil {
		stable := modrinth.StableVersions(versions, p.MinecraftVersion, p.Loader)
		if len(stable) > 0 {
			view.field("Latest stable", stable[0].VersionNumber)
		}
	} else if debugMode {
		view.caution("Releases unavailable: " + err.Error())
	}
	return nil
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
