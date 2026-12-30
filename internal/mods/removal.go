package mods

import (
	"fmt"

	"mcpkg/internal/profiles"
)

// ValidateRemoval protects the required dependency closure of installed mods.
func ValidateRemoval(p *profiles.Profile, name string) error {
	idx := p.Index(name)
	if idx < 0 {
		return fmt.Errorf("mod %q is not tracked", name)
	}
	wanted := p.Mods[idx]
	for _, mod := range p.Mods {
		if mod.ProjectID == wanted.ProjectID {
			continue
		}
		for _, dep := range mod.Dependencies {
			if dep.Type != "required" {
				continue
			}
			if dep.ProjectID == wanted.ProjectID || dep.VersionID == wanted.VersionID && dep.VersionID != "" {
				return fmt.Errorf("cannot remove %s: still required by %s", wanted.Slug, mod.Slug)
			}
		}
	}
	return nil
}
