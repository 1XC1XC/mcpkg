package mods

import (
	"fmt"
	"strings"

	"mcpkg/profiles"
)

// reconcileAdoption recognizes an identical locally installed release even if
// the existing JAR has a different filename than Modrinth's canonical name.
// This is an explicit --adopt operation. It changes only the proposed plan,
// never user files, and checksums are verified again before persistence.
func reconcileAdoption(p *profiles.Profile, plan []Planned) error {
	inventory, err := Inventory(p)
	if err != nil {
		return err
	}
	for i := range plan {
		entry := &plan[i]
		if p.Index(entry.ProjectID) >= 0 {
			continue
		}
		sha1Expected := entry.File.Hashes["sha1"]
		sha512Expected := entry.File.Hashes["sha512"]
		if sha1Expected == "" && sha512Expected == "" {
			continue
		}
		for _, local := range inventory {
			if local.Managed != nil || local.Status != "recognized" {
				continue
			}
			if sha1Expected != "" && !strings.EqualFold(local.SHA1, sha1Expected) {
				continue
			}
			if sha512Expected != "" && !strings.EqualFold(local.SHA512, sha512Expected) {
				continue
			}
			if entry.File.Filename == local.Filename {
				break
			}
			entry.File.Filename = local.Filename
			break
		}
	}
	seen := map[string]bool{}
	for _, entry := range plan {
		if seen[entry.File.Filename] {
			return fmt.Errorf("adoption would reuse %s for multiple mods", entry.File.Filename)
		}
		seen[entry.File.Filename] = true
	}
	return nil
}

// A duplicate on disk is a Fabric Loader conflict regardless of filename.
// Do not choose a victim or remove user files to continue another operation.
func checkDuplicateInventory(p *profiles.Profile) error {
	items, err := Inventory(p)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Status == "conflicting" && strings.HasPrefix(item.Issue, "duplicate Fabric mod ID") {
			return fmt.Errorf("%s: %s; reconcile the duplicate JARs before modifying mods", item.Filename, item.Issue)
		}
	}
	return nil
}
