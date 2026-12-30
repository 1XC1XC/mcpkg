package mods

import (
	"path/filepath"
	"strings"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/profiles"
)

// ExclusionsFromIssues derives a conservative candidate exclusion from a
// recognized Fabric Loader failure. It does not interpret opaque version IDs.
// A 'breaks' issue excludes the source mod; a 'depends' mismatch excludes
// the installed target when it can be identified unambiguously.
func ExclusionsFromIssues(p *profiles.Profile, issues []minecraft.Issue) map[string]map[string]bool {
	banned := make(map[string]map[string]bool)
	for _, issue := range issues {
		if issue.Relation != "breaks" || issue.SourceMod == "" {
			continue
		}
		addIssueExclusion(p, issue.SourceMod, banned)
	}
	if len(banned) > 0 {
		return banned
	}
	for _, issue := range issues {
		if issue.Relation != "depends" || issue.TargetMod == "" {
			continue
		}
		addIssueExclusion(p, issue.TargetMod, banned)
	}
	return banned
}

func addIssueExclusion(p *profiles.Profile, fabricID string, banned map[string]map[string]bool) {
	var match *profiles.InstalledMod
	for i := range p.Mods {
		item := &p.Mods[i]
		installedID := item.FabricID
		if installedID == "" {
			if meta, err := minecraft.ReadFabricMod(filepath.Join(p.ModDir(), item.Filename)); err == nil {
				installedID = meta.ID
			}
		}
		if installedID == "" {
			installedID = item.Slug
		}
		if !strings.EqualFold(installedID, fabricID) {
			continue
		}
		if match != nil {
			return
		} // ambiguous local providers
		match = item
	}
	if match == nil || installedConstraint(p, *match) != "" {
		return
	}
	banned[match.ProjectID] = map[string]bool{match.VersionID: true}
}
