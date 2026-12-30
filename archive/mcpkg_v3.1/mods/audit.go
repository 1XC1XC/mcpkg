package mods

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mcpkg/minecraft"
	"mcpkg/profiles"
)

type Finding struct {
	Kind    string
	Project string
	Detail  string
}

// Audit reads managed and unmanaged local JARs without changing anything.
// Local Fabric constraints are inspected independently of Modrinth metadata.
func Audit(p *profiles.Profile) ([]Finding, error) {
	var findings []Finding
	provided := map[string]string{"minecraft": p.MinecraftVersion}
	if p.LoaderVersion != "" {
		provided["fabricloader"] = p.LoaderVersion
	}
	managedFiles := make(map[string]bool)
	metadata := make(map[string]minecraft.FabricMod)
	for _, installed := range p.Mods {
		managedFiles[installed.Filename] = true
		path := filepath.Join(p.ModDir(), installed.Filename)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			findings = append(findings, Finding{"missing", installed.Slug, "tracked JAR is absent: " + installed.Filename})
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			findings = append(findings, Finding{"unsafe", installed.Slug, "tracked JAR is not a regular file"})
			continue
		}
		if err := verifyHash(path, installed.Hashes); err != nil {
			findings = append(findings, Finding{"integrity", installed.Slug, err.Error()})
		}
		mod, err := minecraft.ReadFabricMod(path)
		if err != nil {
			findings = append(findings, Finding{"undetermined", installed.Slug, fmt.Sprintf("Fabric metadata unavailable: %v", err)})
			continue
		}
		if installed.FabricID != "" && installed.FabricID != mod.ID {
			findings = append(findings, Finding{"drift", installed.Slug, "saved Fabric ID differs from installed JAR"})
		}
		if installed.FabricVersion != "" && installed.FabricVersion != mod.Version {
			findings = append(findings, Finding{"drift", installed.Slug, "saved Fabric version differs from installed JAR"})
		}
		metadata[installed.Slug] = mod
		provided[mod.ID] = mod.Version
		for _, alias := range mod.Provides {
			provided[alias] = mod.Version
		}
	}
	entries, err := os.ReadDir(p.ModDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".jar") || managedFiles[entry.Name()] {
			continue
		}
		findings = append(findings, Finding{"unmanaged", entry.Name(), "JAR exists outside the mcpkg manifest"})
	}
	for slug, mod := range metadata {
		if err := checkFabricPredicates(mod, provided); err != nil {
			findings = append(findings, Finding{"incompatible", slug, err.Error()})
		}
		for id := range mod.Depends {
			if _, ok := provided[id]; !ok {
				findings = append(findings, Finding{"undetermined", slug, "unresolved Fabric dependency " + id + "; could be embedded or unmanaged"})
			}
		}
	}
	for _, orphan := range Orphans(p) {
		findings = append(findings, Finding{"orphan", orphan.Slug, "automatically installed but no longer required by managed roots"})
	}
	return findings, nil
}
