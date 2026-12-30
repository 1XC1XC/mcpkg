package mods

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/profiles"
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
	return inspectFabric(context.Background(), p, plan, stage, nil)
}

func inspectFabric(ctx context.Context, p *profiles.Profile, plan []Planned, stage string, adopted map[string]bool) (map[string]minecraft.FabricMod, error) {
	metadata := make(map[string]minecraft.FabricMod)
	provided := map[string]string{"minecraft": p.MinecraftVersion}
	if p.LoaderVersion != "" {
		provided["fabricloader"] = p.LoaderVersion
	}
	managed := make(map[string]bool)
	for _, item := range p.Mods {
		managed[item.Filename] = true
	}
	for _, item := range plan {
		if adopted[item.ProjectID] {
			managed[item.File.Filename] = true
		}
	}
	inventory, err := inventory(ctx, p, false)
	if err != nil {
		return nil, err
	}
	for _, local := range inventory {
		if managed[local.Filename] || local.Fabric.ID == "" {
			continue
		}
		provided[local.Fabric.ID] = local.Fabric.Version
		for _, alias := range local.Fabric.Provides {
			provided[alias] = local.Fabric.Version
		}
	}
	ids := map[string]string{}
	for _, entry := range plan {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := filepath.Join(stage, entry.File.Filename)
		changed := !isCurrent(p, entry)
		if !changed || adopted[entry.ProjectID] {
			path = filepath.Join(p.ModDir(), entry.File.Filename)
		}
		mod, err := minecraft.ReadFabricMod(path)
		if err != nil {
			if !changed {
				continue
			} // legacy JAR metadata might be unreadable
			return nil, fmt.Errorf("%s: %w", entry.Slug, err)
		}
		if prior, exists := ids[mod.ID]; exists && prior != entry.ProjectID {
			return nil, fmt.Errorf("duplicate Fabric mod ID %s selected by %s and %s", mod.ID, prior, entry.Slug)
		}
		ids[mod.ID] = entry.ProjectID
		metadata[entry.ProjectID] = mod
		provided[mod.ID] = mod.Version
		for _, alias := range mod.Provides {
			provided[alias] = mod.Version
		}
	}
	ordered := make([]string, 0, len(metadata))
	for id := range metadata {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	versions := make(map[string]string, len(plan))
	for _, entry := range plan {
		versions[entry.ProjectID] = entry.Version.ID
	}
	for _, id := range ordered {
		if err := checkFabricPredicates(metadata[id], provided); err != nil {
			return nil, &FabricConflict{ProjectID: id, VersionID: versions[id], Reason: err.Error()}
		}
	}
	return metadata, nil
}

// Prevent two JARs with the same Fabric ID, including an untracked older
// release that has a different filename. Unknown files remain untouched.
func checkUnmanagedFabricConflicts(p *profiles.Profile, plan []Planned, mods map[string]minecraft.FabricMod, adopted map[string]bool) error {
	managed := make(map[string]bool)
	for _, entry := range p.Mods {
		managed[entry.Filename] = true
	}
	for _, entry := range plan {
		if adopted[entry.ProjectID] {
			managed[entry.File.Filename] = true
		}
	}
	entries, err := os.ReadDir(p.ModDir())
	if err != nil {
		return err
	}
	for _, file := range entries {
		if managed[file.Name()] || !strings.EqualFold(filepath.Ext(file.Name()), ".jar") {
			continue
		}
		mod, err := minecraft.ReadFabricMod(filepath.Join(p.ModDir(), file.Name()))
		if err != nil {
			continue // Cannot conclude identity without readable Fabric metadata.
		}
		for _, selected := range plan {
			wanted, known := mods[selected.ProjectID]
			if !known || wanted.ID != mod.ID {
				continue
			}
			return fmt.Errorf("unmanaged JAR %s contains %s %s, which conflicts with selected %s %s; keep the existing JAR unchanged and explicitly adopt its matching release or move it before installing another", file.Name(), mod.ID, mod.Version, selected.Slug, selected.Version.VersionNumber)
		}
	}
	return nil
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
