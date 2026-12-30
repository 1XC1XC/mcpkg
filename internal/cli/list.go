package cli

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/rivo/uniseg"
	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func newList() *cobra.Command {
	var audit, orphans bool
	command := &cobra.Command{Use: "list", Short: "List registered mods and local installation status", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if audit || orphans {
			return listFindings(cmd, audit, orphans)
		}
		return list(cmd, args)
	}}
	command.Flags().BoolVar(&audit, "audit", false, "Inspect integrity and local Fabric metadata without modifications")
	command.Flags().BoolVar(&orphans, "orphans", false, "List automatically installed dependencies with no managed roots")
	return command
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
	if len(entries) == 0 && len(p.Registrations) == 0 {
		view.note("No mods.")
		view.endSection()
		return nil
	}
	rows := make([]inventoryRow, 0, len(entries)+len(p.Registrations))
	for _, item := range entries {
		version, status := localModState(p, item, false)
		row := inventoryRow{name: modLabel(item), version: version, status: status, state: item.Status}
		if m := item.Managed; m != nil {
			row.channel = m.Channel
			row.dependency = m.Automatic && p.RegistrationIndex(m.ProjectID) < 0
			pin := p.Constraint(m.ProjectID)
			if pin != "" && pin != m.VersionID {
				row.target = pinLabel(p, m.ProjectID, pin)
			}
			if view.rich && item.Status == "managed" && !boolFlag(cmd, "debug") {
				row.version = contextualVersion(version, p.MinecraftVersion, p.Loader)
			}
		}
		rows = append(rows, row)
	}
	for _, entry := range pendingRegistrations(p) {
		row := inventoryRow{name: entry.Slug, version: "—", state: "pending", status: "pending install"}
		if entry.VersionID != "" {
			row.version = pinLabel(p, entry.ProjectID, entry.VersionID)
			row.channel = entry.PinChannel
			row.status += ", pinned"
		}
		rows = append(rows, row)
	}
	showModRows(view, rows)
	for _, item := range entries {
		if item.Issue != "" && item.Status == "conflicting" {
			view.caution(item.Filename + ": " + item.Issue)
		}
		if boolFlag(cmd, "debug") {
			view.note("File: " + item.Filename + " SHA1: " + strings.TrimSpace(item.SHA1))
		}
	}
	view.endSection()
	return nil
}

type inventoryRow struct {
	name, version, state, status, channel, target string
	dependency                                    bool
}

func pinLabel(p *profiles.Profile, id, fallback string) string {
	if i := p.RegistrationIndex(id); i >= 0 && p.Registrations[i].PinLabel != "" {
		return p.Registrations[i].PinLabel
	}
	return fallback
}

var channelPart = regexp.MustCompile(`(?i)(?:^|[-+. _])(alpha|beta)(?:$|[-+. _0-9])`)

func releaseLabel(d display, label, channel string) string {
	label = singleLine(label)
	m := channelPart.FindStringSubmatchIndex(label)
	if m != nil && (channel == "" || strings.EqualFold(label[m[2]:m[3]], channel)) {
		return label[:m[2]] + d.paint(colorWarning, label[m[2]:])
	}
	if prerelease(channel) {
		return label + " " + d.paint(colorWarning, "("+channel+")")
	}
	return label
}

func showModRows(d display, rows []inventoryRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].dependency != rows[j].dependency {
			return !rows[i].dependency
		}
		return rows[i].name < rows[j].name
	})
	width := 7
	for _, r := range rows {
		width = max(width, uniseg.StringWidth(singleLine(r.name)))
	}
	if d.rich {
		fmt.Fprintln(d.out, "    "+d.paint(colorMuted, padCells("PROJECT", width)+"  VERSION"))
	}
	dependencies := false
	for _, r := range rows {
		label := releaseLabel(d, r.version, r.channel)
		if !d.rich {
			status := r.status
			if r.target != "" {
				status += " → " + r.target
			}
			if prerelease(r.channel) {
				status += ", " + r.channel
			}
			d.tableRow(0, r.name, r.version, status)
			continue
		}
		if r.dependency && !dependencies {
			fmt.Fprintf(d.out, "\n  %s\n\n", d.paint(colorMuted, "DEPENDENCIES"))
			dependencies = true
		}
		marker := d.paint(colorSuccess, "✓")
		switch r.state {
		case "managed":
		case "pending":
			marker = d.paint(colorMuted, "◌")
		case "recognized", "unknown":
			marker = d.paint(colorAccent, "ⓘ")
			label += "  " + r.state
		default:
			marker = d.paint(colorFailure, "✕")
			label += "  " + r.state
		}
		if strings.Contains(r.status, "pinned") {
			label += " 📍"
		}
		if r.target != "" {
			label += " → " + singleLine(r.target)
		}
		fmt.Fprintf(d.out, "  %s %s  %s\n", marker, padCells(singleLine(r.name), width), label)
	}
}

// Only remove explicit, delimited copies of the active target. Preserve release
// qualifiers such as alpha.0.159, other game versions and arbitrary build metadata.
func contextualVersion(version, game, loader string) string {
	short := strings.TrimPrefix(version, "mc"+game+"-")
	for _, sep := range []string{"+", "-", "_"} {
		if strings.HasSuffix(strings.ToLower(short), sep+strings.ToLower(loader)) {
			short = short[:len(short)-len(sep)-len(loader)]
			break
		}
	}
	short = strings.TrimSuffix(short, "+"+game)
	if short == "" || short[0] < '0' || short[0] > '9' || short == game {
		return version
	}
	return short
}

func pendingRegistrations(p *profiles.Profile) []profiles.Registration {
	installed := make(map[string]bool, len(p.Mods))
	for _, mod := range p.Mods {
		installed[mod.ProjectID] = true
	}
	var pending []profiles.Registration
	for _, entry := range p.Registrations {
		if !installed[entry.ProjectID] {
			pending = append(pending, entry)
		}
	}
	return pending
}

func localModState(p *profiles.Profile, item mods.LocalMod, rich bool) (string, string) {
	version, status := item.Fabric.Version, item.Status
	if item.Managed != nil {
		if status == "managed" || version == "" {
			version = item.Managed.Version
		}
		if constraint := p.Constraint(item.Managed.ProjectID); constraint != "" {
			status += ", pinned"
			if constraint != item.Managed.VersionID {
				status += " (pending)"
			}
		} else if item.Managed.Automatic && p.RegistrationIndex(item.Managed.ProjectID) < 0 {
			status += ", dependency"
		}
	}
	if rich {
		status = strings.Replace(status, "managed, ", "✓ ", 1)
		switch status {
		case "managed":
			status = "✓"
		case "recognized":
			status = "unmanaged"
		case "unknown":
			status = "unidentified"
		}
	}
	return version, status
}

func modLabel(item mods.LocalMod) string {
	if item.Managed != nil {
		return item.Managed.Slug
	}
	if item.Fabric.ID != "" {
		return item.Fabric.ID
	}
	return item.Filename
}

func listFindings(cmd *cobra.Command, audit, orphans bool) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Inventory / " + p.Name)
	if audit {
		findings, err := mods.Audit(p)
		if err != nil {
			return err
		}
		count := 0
		for _, f := range findings {
			if orphans && f.Kind != "orphan" {
				continue
			}
			view.field(f.Kind+" / "+f.Project, f.Detail)
			count++
		}
		if count == 0 {
			view.note("No findings in the local checks")
		}
		return nil
	}
	list := mods.Orphans(p)
	if len(list) == 0 {
		view.note("No managed orphan dependencies")
	}
	for _, m := range list {
		view.field(m.Slug, m.Version)
	}
	return nil
}
