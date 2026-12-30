package mods

import (
	"fmt"
	"sort"

	"mcpkg/internal/profiles"
)

type Finding struct{ Kind, Project, Detail string }

// Audit observes both managed and unmanaged JARs. Embedded or otherwise
// unobserved dependency identities remain undetermined, not known missing.
func Audit(p *profiles.Profile) ([]Finding, error) {
	items, err := Inventory(p)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	provided := map[string]string{"minecraft": p.MinecraftVersion}
	if p.LoaderVersion != "" {
		provided["fabricloader"] = p.LoaderVersion
	}
	for _, item := range items {
		if item.Status == "conflicting" || item.Status == "missing" || item.Status == "unknown" {
			findings = append(findings, Finding{item.Status, item.Filename, item.Issue})
		}
		if item.Managed == nil && item.Status != "missing" {
			findings = append(findings, Finding{"unmanaged", item.Filename, "JAR exists outside the mcpkg manifest"})
		}
		if item.Fabric.ID != "" && item.Status != "conflicting" {
			provided[item.Fabric.ID] = item.Fabric.Version
			for _, alias := range item.Fabric.Provides {
				provided[alias] = item.Fabric.Version
			}
		}
	}
	for _, item := range items {
		mod := item.Fabric
		if mod.ID == "" || item.Status == "conflicting" {
			continue
		}
		if err := checkFabricPredicates(mod, provided); err != nil {
			findings = append(findings, Finding{"incompatible", mod.ID, err.Error()})
		}
		for id := range mod.Depends {
			if _, ok := provided[id]; !ok {
				findings = append(findings, Finding{"undetermined", mod.ID, fmt.Sprintf("unresolved Fabric dependency %s; may be built-in or embedded", id)})
			}
		}
	}
	for _, orphan := range Orphans(p) {
		findings = append(findings, Finding{"orphan", orphan.Slug, "automatic dependency not reachable from explicitly installed projects in the managed dependency graph"})
	}
	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		return a.Detail < b.Detail
	})
	return findings, nil
}
