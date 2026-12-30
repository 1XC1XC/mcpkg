package mods

import (
	"context"
	"fmt"
	"strings"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

// RepairPlan retrieves the exact registered artifact for each damaged or missing JAR.
func RepairPlan(ctx context.Context, client *modrinth.Client, p *profiles.Profile) ([]Planned, error) {
	var plan []Planned
	for _, installed := range p.Mods {
		entry := Planned{
			ProjectID: installed.ProjectID,
			Slug:      installed.Slug,
			Version:   modrinth.Version{ID: installed.VersionID},
			File:      modrinth.File{Filename: installed.Filename},
		}
		if isCurrent(p, entry) {
			continue
		}
		version, err := client.Version(ctx, installed.VersionID)
		if err != nil {
			return nil, fmt.Errorf("look up %s release %s: %w", installed.Slug, installed.VersionID, err)
		}
		if version.ID != installed.VersionID || version.ProjectID != installed.ProjectID {
			return nil, fmt.Errorf("release identity differs from the manifest for %s", installed.Slug)
		}
		file, err := repairArtifact(version.Files, installed)
		if err != nil {
			return nil, err
		}
		entry.File = file
		entry.Version = version
		plan = append(plan, entry)
	}
	return plan, nil
}

// Adoption can record a local filename that differs from Modrinth's filename.
func repairArtifact(files []modrinth.File, installed profiles.InstalledMod) (modrinth.File, error) {
	var match modrinth.File
	hasRecordedHash := installed.Hashes["sha512"] != "" || installed.Hashes["sha1"] != ""
	matches := 0
	for _, file := range files {
		if file.Hashes["sha512"] == "" && file.Hashes["sha1"] == "" {
			continue
		}
		if !artifactMatches(file, installed) {
			continue
		}
		if file.Filename == installed.Filename {
			return file, nil
		}
		if hasRecordedHash {
			match = file
			matches++
		}
	}
	if matches == 1 {
		match.Filename = installed.Filename
		return match, nil
	}
	return modrinth.File{}, fmt.Errorf("release %s has no unambiguous checksummed artifact for %s", installed.VersionID, installed.Filename)
}

func artifactMatches(file modrinth.File, installed profiles.InstalledMod) bool {
	for _, algorithm := range []string{"sha512", "sha1"} {
		if expected := installed.Hashes[algorithm]; expected != "" && !strings.EqualFold(file.Hashes[algorithm], expected) {
			return false
		}
	}
	return true
}
