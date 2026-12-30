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
	"sort"
	"strings"

	"mcpkg/minecraft"
	"mcpkg/profiles"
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
		path := filepath.Join(p.ModDir(), name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			item.Status = "conflicting"
			item.Issue = "non-regular JAR"
			result = append(result, item)
			continue
		}
		if item.Managed != nil && (item.Managed.Hashes["sha512"] != "" || item.Managed.Hashes["sha1"] != "") {
			if err := verifyHash(path, item.Managed.Hashes); err != nil {
				item.Status = "conflicting"
				item.Issue = err.Error()
			}
		}
		if mod, err := minecraft.ReadFabricMod(path); err == nil {
			item.Fabric = mod
			if item.Managed == nil {
				item.Status = "recognized"
			}
			if item.Managed != nil && item.Managed.FabricID != "" && item.Managed.FabricID != mod.ID {
				item.Status = "conflicting"
				item.Issue = "Fabric identity differs from manifest"
			}
		} else if item.Status != "conflicting" {
			item.Status = "unknown"
			item.Issue = err.Error()
		}
		if file, err := os.Open(path); err == nil {
			h, h512 := sha1.New(), sha512.New()
			_, copyErr := io.Copy(io.MultiWriter(h, h512), file)
			file.Close()
			if copyErr == nil {
				item.SHA1 = hex.EncodeToString(h.Sum(nil))
				item.SHA512 = hex.EncodeToString(h512.Sum(nil))
			}
		}
		result = append(result, item)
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
