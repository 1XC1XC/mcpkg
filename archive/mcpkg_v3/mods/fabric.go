package mods

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"mcpkg/minecraft"
	"mcpkg/profiles"
)

// FabricConflict identifies the offending candidate release for backtracking.
type FabricConflict struct {
	ProjectID string
	VersionID string
	Reason    string
}

func (e *FabricConflict) Error() string { return e.Reason }

// InspectFabric validates known local Fabric constraints before committing a
// staged installation. A missing existing JAR is unknown; a newly downloaded
// artifact must be a readable Fabric JAR.
func InspectFabric(p *profiles.Profile, plan []Planned, stage string) (map[string]minecraft.FabricMod, error) {
	metadata := make(map[string]minecraft.FabricMod)
	provided := map[string]string{"minecraft": p.MinecraftVersion}
	if p.LoaderVersion != "" {
		provided["fabricloader"] = p.LoaderVersion
	}
	for _, entry := range plan {
		path := filepath.Join(stage, entry.File.Filename)
		changed := !isCurrent(p, entry)
		if !changed {
			path = filepath.Join(p.ModDir(), entry.File.Filename)
		}
		mod, err := minecraft.ReadFabricMod(path)
		if err != nil {
			if !changed && os.IsNotExist(err) {
				continue
			}
			if !changed {
				continue
			} // preserve unknown legacy JAR metadata
			return nil, fmt.Errorf("%s: %w", entry.Slug, err)
		}
		metadata[entry.ProjectID] = mod
		provided[mod.ID] = mod.Version
		for _, alias := range mod.Provides {
			provided[alias] = mod.Version
		}
	}
	ids := make([]string, 0, len(metadata))
	for id := range metadata {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		mod := metadata[id]
		if err := checkFabricPredicates(mod, provided); err != nil {
			var entry Planned
			for _, item := range plan {
				if item.ProjectID == id {
					entry = item
					break
				}
			}
			return nil, &FabricConflict{ProjectID: id, VersionID: entry.Version.ID, Reason: err.Error()}
		}
	}
	return metadata, nil
}

func checkFabricPredicates(mod minecraft.FabricMod, provided map[string]string) error {
	for id, predicates := range mod.Depends {
		installed, exists := provided[id]
		if !exists {
			continue
		} // unresolved ID: do not infer a missing dependency without complete inventory
		matches, known := minecraft.Predicate(installed, predicates)
		if known && !matches {
			return fmt.Errorf("Fabric %s %s requires %s %v; installed %s", mod.ID, mod.Version, id, predicates, installed)
		}
	}
	for id, predicates := range mod.Breaks {
		installed, exists := provided[id]
		if !exists {
			continue
		}
		matches, known := minecraft.Predicate(installed, predicates)
		if known && matches {
			return fmt.Errorf("Fabric %s %s is incompatible with %s %s (constraint %v)", mod.ID, mod.Version, id, installed, predicates)
		}
	}
	return nil
}

func recordFabric(installed *profiles.InstalledMod, mod minecraft.FabricMod) {
	installed.FabricID, installed.FabricVersion = mod.ID, mod.Version
	installed.FabricProvides = append([]string(nil), mod.Provides...)
	installed.FabricRequirements = nil
	for id, predicates := range mod.Depends {
		installed.FabricRequirements = append(installed.FabricRequirements, profiles.FabricRequirement{
			ModID: id, Type: "depends", Predicates: predicates,
		})
	}
	for id, predicates := range mod.Breaks {
		installed.FabricRequirements = append(installed.FabricRequirements, profiles.FabricRequirement{
			ModID: id, Type: "breaks", Predicates: predicates,
		})
	}
	for kind, requirements := range map[string]map[string][]string{
		"recommends": mod.Recommends, "suggests": mod.Suggests, "conflicts": mod.Conflicts,
	} {
		for id, predicates := range requirements {
			installed.FabricRequirements = append(installed.FabricRequirements, profiles.FabricRequirement{
				ModID: id, Type: kind, Predicates: predicates,
			})
		}
	}
	sort.Slice(installed.FabricRequirements, func(i, j int) bool {
		return installed.FabricRequirements[i].ModID < installed.FabricRequirements[j].ModID
	})
}
