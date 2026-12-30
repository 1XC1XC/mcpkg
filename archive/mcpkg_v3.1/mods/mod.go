package mods

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"mcpkg/modrinth"
	"mcpkg/profiles"
)

type Request struct {
	Project string
	Version string // Optional Modrinth version ID or exact version number.
}

type Planned struct {
	ProjectID string
	Slug      string
	Version   modrinth.Version
	File      modrinth.File
	Explicit  bool
}

func (p Planned) Installed() profiles.InstalledMod {
	mod := profiles.InstalledMod{
		ProjectID: p.ProjectID, Slug: p.Slug,
		VersionID: p.Version.ID, Version: p.Version.VersionNumber,
		Filename: p.File.Filename, Hashes: p.File.Hashes,
		Automatic: !p.Explicit,
	}
	for _, dep := range p.Version.Dependencies {
		mod.Dependencies = append(mod.Dependencies, profiles.DependencyRecord{
			ProjectID: dep.ProjectID, VersionID: dep.VersionID, Type: dep.Type,
		})
	}
	return mod
}

// Orphans returns auto-installed mods no longer reachable through required
// dependency edges from an explicitly installed project.
func Orphans(p *profiles.Profile) []profiles.InstalledMod {
	edges := make(map[string][]string)
	versions := make(map[string]string)
	for _, mod := range p.Mods {
		versions[mod.VersionID] = mod.ProjectID
	}
	for _, mod := range p.Mods {
		for _, dep := range mod.Dependencies {
			if dep.Type != "required" {
				continue
			}
			project := dep.ProjectID
			if project == "" {
				project = versions[dep.VersionID]
			}
			if project != "" {
				edges[mod.ProjectID] = append(edges[mod.ProjectID], project)
			}
		}
	}
	reachable := make(map[string]bool)
	var walk func(string)
	walk = func(id string) {
		if reachable[id] {
			return
		}
		reachable[id] = true
		for _, child := range edges[id] {
			walk(child)
		}
	}
	for _, mod := range p.Mods {
		if !mod.Automatic {
			walk(mod.ProjectID)
		}
	}
	var orphaned []profiles.InstalledMod
	for _, mod := range p.Mods {
		if mod.Automatic && !reachable[mod.ProjectID] {
			orphaned = append(orphaned, mod)
		}
	}
	return orphaned
}

func Select(ctx context.Context, client *modrinth.Client, p *profiles.Profile, req Request) (Planned, error) {
	if strings.TrimSpace(req.Project) == "" {
		return Planned{}, errors.New("mod ID or slug is required")
	}
	project, err := client.Project(ctx, req.Project)
	if err != nil {
		return Planned{}, err
	}
	if project.ProjectType != "mod" {
		return Planned{}, fmt.Errorf("%q is not a mod", req.Project)
	}
	version, err := chooseVersion(ctx, client, p, project, req.Version)
	if err != nil {
		return Planned{}, fmt.Errorf("%s: %w", project.Slug, err)
	}
	if version.ProjectID != project.ID {
		return Planned{}, fmt.Errorf("version %s belongs to a different project", version.ID)
	}
	switch version.Assess(p.MinecraftVersion, p.Loader) {
	case modrinth.Incompatible:
		return Planned{}, fmt.Errorf("%s version %s does not support Minecraft %s / %s", project.Slug, version.VersionNumber, p.MinecraftVersion, p.Loader)
	case modrinth.Undetermined:
		return Planned{}, fmt.Errorf("%s version %s: missing Minecraft or loader compatibility metadata; cannot verify", project.Slug, version.VersionNumber)
	}
	file, ok := version.PrimaryFile()
	if !ok {
		return Planned{}, fmt.Errorf("%s version %s has no download file", project.Slug, version.VersionNumber)
	}
	return Planned{ProjectID: project.ID, Slug: project.Slug, Version: version, File: file}, nil
}

func chooseVersion(ctx context.Context, client *modrinth.Client, p *profiles.Profile, project modrinth.Project, requested string) (modrinth.Version, error) {
	if requested == "" {
		return client.Latest(ctx, project.ID, p.MinecraftVersion, p.Loader)
	}
	version, err := client.Version(ctx, requested)
	if err == nil && version.ID != "" {
		return version, nil
	}
	versions, err := client.Versions(ctx, project.ID, p.MinecraftVersion, p.Loader)
	if err != nil {
		return modrinth.Version{}, err
	}
	for _, version := range versions {
		if modrinth.MatchesRelease(version.VersionNumber, requested) {
			return version, nil
		}
	}
	return modrinth.Version{}, fmt.Errorf("version %q not found", requested)
}
