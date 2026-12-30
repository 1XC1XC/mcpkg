package mods

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mcpkg/profiles"
)

func ValidatePlan(p *profiles.Profile, plan []Planned) error {
	names := make(map[string]string)
	for _, entry := range plan {
		name := entry.File.Filename
		if filepath.Base(name) != name || strings.ToLower(filepath.Ext(name)) != ".jar" || name == "" || name == "." {
			return fmt.Errorf("invalid jar name %q", name)
		}
		if other, exists := names[name]; exists && other != entry.ProjectID {
			return fmt.Errorf("filename collision: %s", name)
		}
		if !entry.Version.Compatible(p.MinecraftVersion, p.Loader) {
			return fmt.Errorf("incompatible version %s", entry.Version.ID)
		}
		names[name] = entry.ProjectID
	}
	return validateIncompatible(p, plan)
}

func validateIncompatible(p *profiles.Profile, plan []Planned) error {
	present := make(map[string]string)
	for _, installed := range p.Mods {
		present[installed.ProjectID] = installed.VersionID
	}
	for _, entry := range plan {
		present[entry.ProjectID] = entry.Version.ID
	}
	for _, entry := range plan {
		if err := checkIncompatible(entry, present); err != nil {
			return err
		}
	}
	return nil
}

func checkIncompatible(entry Planned, present map[string]string) error {
	for _, dependency := range entry.Version.Dependencies {
		if dependency.Type != "incompatible" {
			continue
		}
		version, exists := present[dependency.ProjectID]
		if exists && (dependency.VersionID == "" || version == dependency.VersionID) {
			return fmt.Errorf("%s is incompatible with installed project %s", entry.Slug, dependency.ProjectID)
		}
	}
	return nil
}

func HasChanges(p *profiles.Profile, plan []Planned) bool {
	for _, entry := range plan {
		if !isCurrent(p, entry) {
			return true
		}
	}
	return false
}

func isCurrent(p *profiles.Profile, entry Planned) bool {
	index := p.Index(entry.ProjectID)
	if index < 0 || p.Mods[index].VersionID != entry.Version.ID || p.Mods[index].Filename != entry.File.Filename {
		return false
	}
	info, err := os.Stat(filepath.Join(p.ModDir(), entry.File.Filename))
	return err == nil && info.Mode().IsRegular()
}

var ErrNoChanges = errors.New("no changes")
