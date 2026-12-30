package minecraft

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mcpkg/profiles"
)

// PackMetadata describes installed components, not remote compatibility claims.
// A missing component is unknown unless an alternative loader is explicitly present.
type PackMetadata struct {
	Present             bool
	MinecraftVersion    string
	IntermediaryVersion string
	Loader              string
	LoaderVersion       string
}

type packComponent struct {
	UID           string `json:"uid"`
	Version       string `json:"version"`
	CachedVersion string `json:"cachedVersion"`
}

func LauncherName(id string) string {
	switch strings.ToLower(id) {
	case "multimc":
		return "MultiMC"
	case "prism":
		return "Prism Launcher"
	case "minecraft":
		return "Minecraft"
	case "other":
		return "Other"
	default:
		return id
	}
}

// ReadPack reads a single mmc-pack.json without traversing any game content.
func ReadPack(instanceDir string) (PackMetadata, error) {
	path := filepath.Join(instanceDir, "mmc-pack.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return PackMetadata{}, nil
	}
	if err != nil {
		return PackMetadata{}, fmt.Errorf("inspect instance metadata: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return PackMetadata{}, fmt.Errorf("invalid mmc-pack.json: expected a regular file under 1 MiB")
	}
	file, err := os.Open(path)
	if err != nil {
		return PackMetadata{}, err
	}
	defer file.Close()
	var data struct {
		Components []packComponent `json:"components"`
	}
	if err := json.NewDecoder(io.LimitReader(file, 1024*1024+1)).Decode(&data); err != nil {
		return PackMetadata{}, fmt.Errorf("parse mmc-pack.json: %w", err)
	}
	if len(data.Components) == 0 {
		return PackMetadata{}, errors.New("mmc-pack.json has no components")
	}
	return parseComponents(data.Components)
}

func parseComponents(components []packComponent) (PackMetadata, error) {
	result := PackMetadata{Present: true}
	seen := make(map[string]string)
	for _, component := range components {
		version := component.Version
		if version == "" {
			version = component.CachedVersion
		}
		if prior, exists := seen[component.UID]; exists {
			if prior != version {
				return PackMetadata{}, fmt.Errorf("conflicting %s components", component.UID)
			}
			continue
		}
		seen[component.UID] = version
		if err := assignComponent(&result, component.UID, version); err != nil {
			return PackMetadata{}, err
		}
	}
	return result, nil
}

func assignComponent(meta *PackMetadata, uid, version string) error {
	switch uid {
	case "net.minecraft":
		meta.MinecraftVersion = version
	case "net.fabricmc.intermediary":
		meta.IntermediaryVersion = version
	case "net.fabricmc.fabric-loader":
		meta.Loader, meta.LoaderVersion = "fabric", version
	case "org.quiltmc.quilt-loader", "net.minecraftforge", "net.neoforged", "net.neoforged.neoforge":
		if meta.Loader != "" && meta.Loader != uid {
			return errors.New("multiple mod loaders present in instance metadata")
		}
		meta.Loader, meta.LoaderVersion = uid, version
	}
	return nil
}

// InspectProfile checks persisted values against local launcher evidence.
// Missing metadata is undetermined, never silently rewritten.
func InspectProfile(p *profiles.Profile) (PackMetadata, error) {
	if p.InstanceDir == "" || (p.Launcher != "multimc" && p.Launcher != "prism") {
		return PackMetadata{}, nil
	}
	meta, err := ReadPack(p.InstanceDir)
	if err != nil {
		return meta, fmt.Errorf("%s: %w", p.Name, err)
	}
	if !meta.Present {
		return meta, nil
	}
	if meta.MinecraftVersion != "" && meta.MinecraftVersion != p.MinecraftVersion {
		return meta, fmt.Errorf("%s: installed Minecraft %s differs from saved profile %s; review instance and recreate or update the profile explicitly", p.Name, meta.MinecraftVersion, p.MinecraftVersion)
	}
	if meta.Loader != "" && meta.Loader != p.Loader {
		return meta, fmt.Errorf("%s: installed loader %s differs from saved profile %s", p.Name, meta.Loader, p.Loader)
	}
	if meta.LoaderVersion != "" && p.LoaderVersion != "" && meta.LoaderVersion != p.LoaderVersion {
		return meta, fmt.Errorf("%s: installed Fabric Loader %s differs from saved profile %s; review profile metadata", p.Name, meta.LoaderVersion, p.LoaderVersion)
	}
	return meta, nil
}

// RequireFabric confirms the loader for operations that depend on Fabric.
// A missing pack is not evidence against manually configured installations.
func RequireFabric(p *profiles.Profile) (PackMetadata, error) {
	meta, err := InspectProfile(p)
	if err != nil {
		return meta, err
	}
	if meta.Present && meta.Loader == "" {
		return meta, fmt.Errorf("%s: Fabric Loader is not identified in mmc-pack.json; install Fabric in the launcher before changing mods", p.Name)
	}
	return meta, nil
}
