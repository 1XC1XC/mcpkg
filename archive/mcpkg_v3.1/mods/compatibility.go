package mods

import (
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mcpkg/minecraft"
	"mcpkg/modrinth"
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
		switch entry.Version.Assess(p.MinecraftVersion, p.Loader) {
		case modrinth.Incompatible:
			return fmt.Errorf("incompatible version %s", entry.Version.ID)
		case modrinth.Undetermined:
			return fmt.Errorf("cannot verify version %s: missing compatibility metadata", entry.Version.ID)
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
		if dependency.Type != "incompatible" || !conflictsWithInstalled(dependency, present) {
			continue
		}
		return fmt.Errorf("%s conflicts with installed dependency %s", entry.Slug, dependencyIdentifier(dependency))
	}
	return nil
}

func conflictsWithInstalled(dependency modrinth.Dependency, present map[string]string) bool {
	if dependency.ProjectID != "" {
		version, exists := present[dependency.ProjectID]
		return exists && (dependency.VersionID == "" || version == dependency.VersionID)
	}
	if dependency.VersionID == "" {
		return false
	}
	for _, version := range present {
		if version == dependency.VersionID {
			return true
		}
	}
	return false
}

func dependencyIdentifier(dependency modrinth.Dependency) string {
	if dependency.ProjectID != "" {
		return dependency.ProjectID
	}
	return dependency.VersionID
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
	path := filepath.Join(p.ModDir(), entry.File.Filename)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if stored := p.Mods[index].Hashes; stored["sha512"] != "" || stored["sha1"] != "" {
		if verifyHash(path, stored) != nil {
			return false
		}
	}
	if p.Mods[index].FabricID != "" {
		mod, err := minecraft.ReadFabricMod(path)
		if err != nil || mod.ID != p.Mods[index].FabricID || mod.Version != p.Mods[index].FabricVersion {
			return false
		}
	}
	return true
}

var ErrNoChanges = errors.New("no changes")

// verifyHash confirms a managed artifact still matches its recorded Modrinth hash.
func verifyHash(path string, hashes map[string]string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	sha512Sum, sha1Sum := sha512.New(), sha1.New()
	if _, err := io.Copy(io.MultiWriter(sha512Sum, sha1Sum), file); err != nil {
		return err
	}
	if expected := hashes["sha512"]; expected != "" && !strings.EqualFold(expected, hex.EncodeToString(sha512Sum.Sum(nil))) {
		return errors.New("managed JAR SHA-512 does not match manifest")
	}
	if expected := hashes["sha1"]; expected != "" && !strings.EqualFold(expected, hex.EncodeToString(sha1Sum.Sum(nil))) {
		return errors.New("managed JAR SHA-1 does not match manifest")
	}
	return nil
}
