package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/mods"
)

func newList() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List installed Fabric mods, including unmanaged JARs", Args: cobra.NoArgs, RunE: list}
}

func list(cmd *cobra.Command, _ []string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	entries, err := mods.Inventory(p)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Mods / " + p.Name)
	if len(entries) == 0 {
		view.note("No mods.")
		return nil
	}
	width := len("PROJECT")
	for _, m := range entries {
		name := m.Fabric.ID
		if m.Managed != nil {
			name = m.Managed.Slug
		}
		if len(name) > width {
			width = len(name)
		}
	}
	width += 2
	view.columns(width, "PROJECT", "VERSION", "STATUS")
	for _, m := range entries {
		name := m.Fabric.ID
		version := m.Fabric.Version
		if m.Managed != nil {
			name = m.Managed.Slug
			if m.Status == "managed" {
				version = m.Managed.Version
			} else if version == "" {
				version = m.Managed.Version
			}
		}
		if name == "" {
			name = m.Filename
		}
		status := m.Status
		if m.Managed != nil && m.Managed.Pinned {
			status += ", pinned"
		}
		if m.Managed != nil && m.Managed.Automatic {
			status += ", dependency"
		}
		if view.rich {
			view.row(width, name, version, status)
		} else {
			fmt.Fprintf(view.out, "%-*s  %-23s  %s\n", width, name, version, status)
		}
		if m.Issue != "" && m.Status == "conflicting" {
			view.caution(m.Filename + ": " + m.Issue)
		}
		if debugMode {
			view.note("File: " + m.Filename + " SHA1: " + strings.TrimSpace(m.SHA1))
		}
	}
	return nil
}
