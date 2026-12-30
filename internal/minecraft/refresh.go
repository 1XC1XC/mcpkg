package minecraft

import (
	"errors"
	"fmt"

	"mcpkg/internal/profiles"
)

// RefreshProfile reconciles a launcher-updated Fabric Loader version without
// changing Minecraft versions or the installed mod manifest.
func RefreshProfile(name string) (*profiles.Profile, bool, error) {
	unlock, err := profiles.Lock(name)
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	p, err := profiles.Load(name)
	if err != nil {
		return nil, false, err
	}
	if p.InstanceDir == "" {
		return nil, false, errors.New("profile has no registered launcher instance metadata")
	}
	meta, err := ReadPack(p.InstanceDir)
	if err != nil {
		return nil, false, err
	}
	if !meta.Present || meta.MinecraftVersion == "" || meta.Loader != "fabric" || meta.LoaderVersion == "" {
		return nil, false, errors.New("complete Minecraft and Fabric metadata is required in mmc-pack.json")
	}
	if meta.MinecraftVersion != p.MinecraftVersion {
		return nil, false, fmt.Errorf("Minecraft changed from %s to %s; refresh does not migrate installed mods across game versions", p.MinecraftVersion, meta.MinecraftVersion)
	}
	if p.LoaderVersion == meta.LoaderVersion {
		return p, false, nil
	}
	p.LoaderVersion = meta.LoaderVersion
	if err := profiles.Save(p); err != nil {
		return nil, false, err
	}
	return p, true, nil
}
