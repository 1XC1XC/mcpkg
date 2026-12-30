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
}

func (p Planned) Installed() profiles.InstalledMod {
	return profiles.InstalledMod{
		ProjectID: p.ProjectID,
		Slug:      p.Slug,
		VersionID: p.Version.ID,
		Version:   p.Version.VersionNumber,
		Filename:  p.File.Filename,
	}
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
	if !version.Compatible(p.MinecraftVersion, p.Loader) {
		return Planned{}, fmt.Errorf("%s version %s does not support %s/%s", project.Slug, version.VersionNumber, p.MinecraftVersion, p.Loader)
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
		if version.VersionNumber == requested {
			return version, nil
		}
	}
	return modrinth.Version{}, fmt.Errorf("version %q not found", requested)
}
