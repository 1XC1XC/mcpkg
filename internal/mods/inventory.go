package mods

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/profiles"
)

// LocalMod is an observed on-disk artifact, never an inferred manifest entry.
// Recognized means the Fabric identity is known, not that ownership was adopted.
type LocalMod struct {
	Filename string
	Fabric   minecraft.FabricMod
	Status   string // managed, recognized, unknown, conflicting, missing
	Managed  *profiles.InstalledMod
	Issue    string
	SHA1     string
	SHA512   string
}

func Inventory(p *profiles.Profile) ([]LocalMod, error) {
	return inventory(context.Background(), p, true)
}

func inventory(ctx context.Context, p *profiles.Profile, includeHashes bool) ([]LocalMod, error) {
	entries, err := os.ReadDir(p.ModDir())
	if errors.Is(err, os.ErrNotExist) {
		entries = nil
	} else if err != nil {
		return nil, err
	}
	tracked := make(map[string]*profiles.InstalledMod)
	for i := range p.Mods {
		tracked[p.Mods[i].Filename] = &p.Mods[i]
	}
	observed := make(map[string]bool)
	var result []LocalMod
	for _, entry := range entries {
		name := entry.Name()
		if !strings.EqualFold(filepath.Ext(name), ".jar") {
			continue
		}
		item := LocalMod{Filename: name, Status: "unknown", Managed: tracked[name]}
		if item.Managed != nil {
			item.Status = "managed"
		}
		observed[name] = true
		result = append(result, item)
	}
	// Each worker owns one slot. Merge duplicate IDs only after every read finishes.
	dir := p.ModDir()
	err = parallel(ctx, len(result), func(_ context.Context, i int) error {
		item := result[i]
		result[i] = inspectLocalJar(filepath.Join(dir, item.Filename), item, includeHashes)
		return nil
	})
	if err != nil {
		return nil, err
	}
	byFabric := map[string][]int{}
	for i := range result {
		if id := result[i].Fabric.ID; id != "" {
			byFabric[id] = append(byFabric[id], i)
		}
	}
	for id, positions := range byFabric {
		if len(positions) < 2 {
			continue
		}
		for _, i := range positions {
			result[i].Status = "conflicting"
			result[i].Issue = fmt.Sprintf("duplicate Fabric mod ID %s (%d JARs)", id, len(positions))
		}
	}
	for _, mod := range p.Mods {
		if !observed[mod.Filename] {
			copy := mod
			result = append(result, LocalMod{Filename: mod.Filename, Managed: &copy, Status: "missing", Issue: "tracked file absent"})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Filename < result[j].Filename })
	return result, nil
}

func inspectLocalJar(path string, item LocalMod, includeHashes bool) LocalMod {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		item.Status, item.Issue = "conflicting", "non-regular JAR"
		return item
	}
	if includeHashes {
		inspectLocalHashes(path, &item)
	}
	mod, err := minecraft.ReadFabricMod(path)
	if err != nil {
		if item.Status != "conflicting" {
			item.Status, item.Issue = "unknown", err.Error()
		}
		return item
	}
	item.Fabric = mod
	if item.Managed == nil {
		item.Status = "recognized"
		return item
	}
	if item.Managed.FabricID != "" && item.Managed.FabricID != mod.ID {
		item.Status, item.Issue = "conflicting", "Fabric identity differs from manifest"
	}
	return item
}

func inspectLocalHashes(path string, item *LocalMod) {
	var err error
	item.SHA1, item.SHA512, err = jarHashes(path)
	if item.Managed != nil && (item.Managed.Hashes["sha512"] != "" || item.Managed.Hashes["sha1"] != "") {
		if err == nil {
			err = verifyDigests(item.Managed.Hashes, item.SHA1, item.SHA512)
		}
		if err != nil {
			item.Status, item.Issue = "conflicting", err.Error()
		}
	}
}
