package profiles

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var profileName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func ConfigDir() (string, error) {
	if path := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(path) {
		return filepath.Join(path, "mcpkg"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "mcpkg"), nil
}

func StateDir() (string, error) {
	if path := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(path) {
		return filepath.Join(path, "mcpkg"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "mcpkg"), nil
}

func ValidName(name string) bool {
	return profileName.MatchString(name)
}

func Validate(p *Profile) error {
	if p.SchemaVersion > schemaVersion {
		return errors.New("unsupported future profile schema")
	}
	if !ValidName(p.Name) {
		return errors.New("profile name must use letters, numbers, underscores, or hyphens")
	}
	if strings.TrimSpace(p.MinecraftVersion) == "" {
		return errors.New("Minecraft version is required")
	}
	if p.Loader != "fabric" {
		return errors.New("only the Fabric loader is supported")
	}
	if !filepath.IsAbs(p.GameDir) || filepath.Clean(p.GameDir) == string(filepath.Separator) {
		return errors.New("game directory must be an absolute non-root path")
	}
	if p.InstanceDir != "" && (!filepath.IsAbs(p.InstanceDir) || filepath.Clean(p.InstanceDir) == string(filepath.Separator)) {
		return errors.New("instance directory must be an absolute non-root path")
	}
	registered := make(map[string]bool)
	for _, entry := range p.Registrations {
		if entry.ProjectID == "" || registered[entry.ProjectID] {
			return errors.New("invalid or duplicate registered project")
		}
		registered[entry.ProjectID] = true
	}
	filenames := make(map[string]bool)
	projects := make(map[string]bool)
	for _, mod := range p.Mods {
		if filepath.Base(mod.Filename) != mod.Filename || !strings.EqualFold(filepath.Ext(mod.Filename), ".jar") {
			return errors.New("tracked mod contains unsafe jar filename")
		}
		if filenames[mod.Filename] {
			return errors.New("profile contains duplicate jar filenames")
		}
		filenames[mod.Filename] = true
		if mod.ProjectID == "" || mod.VersionID == "" {
			return errors.New("tracked mod is missing Modrinth project or release ID")
		}
		if projects[mod.ProjectID] {
			return errors.New("profile contains duplicate Modrinth projects")
		}
		projects[mod.ProjectID] = true
	}
	return nil
}

func writeConfig(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".mcpkg-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
