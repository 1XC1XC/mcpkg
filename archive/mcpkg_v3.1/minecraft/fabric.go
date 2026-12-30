package minecraft

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// FabricMod preserves local metadata provenance. Fabric IDs are not Modrinth
// project IDs, and version predicates refer to Fabric mod versions.
type FabricMod struct {
	ID          string              `json:"id"`
	Version     string              `json:"version"`
	Environment string              `json:"environment"`
	Depends     map[string][]string `json:"-"`
	Breaks      map[string][]string `json:"-"`
	Recommends  map[string][]string `json:"-"`
	Suggests    map[string][]string `json:"-"`
	Conflicts   map[string][]string `json:"-"`
	Provides    []string            `json:"provides"`
	Nested      []string            `json:"-"`
}

// ReadFabricMod inspects only the JAR root and never extracts archive contents.
// A missing metadata file is reported as unknown, not as evidence of compatibility.
func ReadFabricMod(path string) (FabricMod, error) {
	stat, err := os.Lstat(path)
	if err != nil {
		return FabricMod{}, err
	}
	if !stat.Mode().IsRegular() {
		return FabricMod{}, fmt.Errorf("non-regular JAR: %s", path)
	}
	jar, err := zip.OpenReader(path)
	if err != nil {
		return FabricMod{}, fmt.Errorf("read JAR %s: %w", path, err)
	}
	defer jar.Close()
	for _, item := range jar.File {
		if item.Name != "fabric.mod.json" {
			continue
		}
		if item.UncompressedSize64 > 1<<20 || !item.Mode().IsRegular() {
			return FabricMod{}, errors.New("unsafe fabric.mod.json archive member")
		}
		stream, err := item.Open()
		if err != nil {
			return FabricMod{}, err
		}
		data, err := io.ReadAll(io.LimitReader(stream, 1<<20+1))
		stream.Close()
		if err != nil {
			return FabricMod{}, err
		}
		if len(data) > 1<<20 {
			return FabricMod{}, errors.New("fabric.mod.json exceeds 1 MiB")
		}
		var raw struct {
			ID          string                     `json:"id"`
			Version     string                     `json:"version"`
			Environment string                     `json:"environment"`
			Depends     map[string]json.RawMessage `json:"depends"`
			Breaks      map[string]json.RawMessage `json:"breaks"`
			Recommends  map[string]json.RawMessage `json:"recommends"`
			Suggests    map[string]json.RawMessage `json:"suggests"`
			Conflicts   map[string]json.RawMessage `json:"conflicts"`
			Provides    []string                   `json:"provides"`
			Jars        []struct {
				File string `json:"file"`
			} `json:"jars"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return FabricMod{}, err
		}
		if raw.ID == "" || raw.Version == "" {
			return FabricMod{}, errors.New("fabric.mod.json lacks mod ID or version")
		}
		mod := FabricMod{ID: raw.ID, Version: raw.Version, Environment: raw.Environment, Provides: raw.Provides}
		if mod.Depends, err = parsePredicates(raw.Depends); err != nil {
			return FabricMod{}, err
		}
		if mod.Breaks, err = parsePredicates(raw.Breaks); err != nil {
			return FabricMod{}, err
		}
		if mod.Recommends, err = parsePredicates(raw.Recommends); err != nil {
			return FabricMod{}, err
		}
		if mod.Suggests, err = parsePredicates(raw.Suggests); err != nil {
			return FabricMod{}, err
		}
		if mod.Conflicts, err = parsePredicates(raw.Conflicts); err != nil {
			return FabricMod{}, err
		}
		for _, nested := range raw.Jars {
			mod.Nested = append(mod.Nested, nested.File)
		}
		return mod, nil
	}
	return FabricMod{}, errors.New("JAR has no root fabric.mod.json")
}

func parsePredicates(raw map[string]json.RawMessage) (map[string][]string, error) {
	result := make(map[string][]string)
	for id, value := range raw {
		var one string
		if err := json.Unmarshal(value, &one); err == nil {
			result[id] = []string{one}
			continue
		}
		var many []string
		if err := json.Unmarshal(value, &many); err != nil || len(many) == 0 {
			return nil, fmt.Errorf("invalid Fabric version predicate for %s", id)
		}
		result[id] = many
	}
	return result, nil
}
