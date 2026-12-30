package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
)

func newInstalledVersion() *cobra.Command {
	return &cobra.Command{Use: "version NAME", Short: "Show installed version and pin status", Args: cobra.ExactArgs(1), ValidArgsFunction: completeInstalled,
		RunE: func(cmd *cobra.Command, args []string) error { return installedVersion(cmd, args[0]) }}
}

func installedVersion(cmd *cobra.Command, name string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	items, err := mods.Inventory(p)
	if err != nil {
		return err
	}
	idx := p.Index(name)
	var matched []mods.LocalMod
	for _, item := range items {
		if idx >= 0 && item.Managed != nil && item.Managed.ProjectID == p.Mods[idx].ProjectID {
			matched = append(matched, item)
			continue
		}
		if idx < 0 && (strings.EqualFold(item.Fabric.ID, name) || strings.EqualFold(strings.TrimSuffix(item.Filename, ".jar"), name)) {
			matched = append(matched, item)
		}
	}
	if len(matched) == 0 {
		if p.RegistrationIndex(name) >= 0 {
			return fmt.Errorf("%s is pending installation; run 'mcpkg mod upgrade'", name)
		}
		return fmt.Errorf("%q is not installed in profile %s", name, p.Name)
	}
	if len(matched) > 1 {
		return fmt.Errorf("multiple JARs match %q; reconcile duplicates", name)
	}
	item := matched[0]
	if item.Status == "missing" {
		return fmt.Errorf("%s is tracked but its JAR is missing: %s", name, item.Filename)
	}
	view := newDisplay(cmd)
	view.heading("Version / " + strings.ToUpper(name))
	version := item.Fabric.Version
	if item.Managed != nil && item.Status == "managed" {
		version = item.Managed.Version
	} else if version == "" && item.Managed != nil {
		version = item.Managed.Version
	}
	view.field("Installed", version)
	view.field("Status", item.Status)
	if item.Managed != nil && item.Fabric.Version != "" {
		view.field("Fabric version", item.Fabric.Version)
	}
	if item.Managed != nil {
		if version := p.Constraint(item.Managed.ProjectID); version != "" {
			view.field("Pinned", version)
		} else {
			view.field("Pinned", "No")
		}
		if boolFlag(cmd, "debug") {
			view.field("Modrinth ID", item.Managed.VersionID)
		}
	} else {
		view.field("Pinned", "Unmanaged")
	}
	if boolFlag(cmd, "debug") {
		view.field("JAR", item.Filename)
		view.field("SHA1", item.SHA1)
	}
	return nil
}
