package mods

import (
	"context"
	"fmt"

	"mcpkg/modrinth"
	"mcpkg/profiles"
)

type resolver struct {
	ctx      context.Context
	client   *modrinth.Client
	profile  *profiles.Profile
	selected map[string]Planned
	visiting map[string]bool
	roots    map[string]Request
	ordered  []Planned
}

// Resolve performs a dependency-first traversal of required Modrinth dependencies.
func Resolve(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request) ([]Planned, error) {
	r := resolver{
		ctx: ctx, client: client, profile: p,
		selected: make(map[string]Planned), visiting: make(map[string]bool), roots: make(map[string]Request),
	}
	for _, request := range requests {
		r.roots[request.Project] = request
	}
	for _, request := range requests {
		if err := r.add(request); err != nil {
			return nil, err
		}
	}
	if err := ValidatePlan(p, r.ordered); err != nil {
		return nil, err
	}
	return r.ordered, nil
}

func (r *resolver) add(request Request) error {
	entry, err := Select(r.ctx, r.client, r.profile, request)
	if err != nil {
		return err
	}
	if prior, exists := r.selected[entry.ProjectID]; exists {
		if prior.Version.ID != entry.Version.ID {
			return fmt.Errorf("conflicting version requirements for %s: %s vs %s", entry.Slug, prior.Version.ID, entry.Version.ID)
		}
		return nil
	}
	if r.visiting[entry.ProjectID] {
		return fmt.Errorf("cyclic required dependency: %s", entry.Slug)
	}
	r.visiting[entry.ProjectID] = true
	for _, dependency := range entry.Version.Dependencies {
		if dependency.Type != "required" {
			continue
		}
		if err := r.addDependency(dependency); err != nil {
			return fmt.Errorf("%s: %w", entry.Slug, err)
		}
	}
	delete(r.visiting, entry.ProjectID)
	r.selected[entry.ProjectID] = entry
	r.ordered = append(r.ordered, entry)
	return nil
}

func (r *resolver) addDependency(dependency modrinth.Dependency) error {
	if dependency.ProjectID != "" && dependency.VersionID == "" {
		if root, exists := r.roots[dependency.ProjectID]; exists {
			return r.add(root)
		}
		if index := r.profile.Index(dependency.ProjectID); index >= 0 {
			return r.add(Request{Project: dependency.ProjectID, Version: r.profile.Mods[index].VersionID})
		}
	}
	if dependency.ProjectID != "" {
		return r.add(Request{Project: dependency.ProjectID, Version: dependency.VersionID})
	}
	if dependency.VersionID == "" {
		return fmt.Errorf("dependency lacks project and version IDs")
	}
	version, err := r.client.Version(r.ctx, dependency.VersionID)
	if err != nil {
		return err
	}
	return r.add(Request{Project: version.ProjectID, Version: version.ID})
}
