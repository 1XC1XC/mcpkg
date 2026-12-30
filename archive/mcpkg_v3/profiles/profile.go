package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

type FabricRequirement struct {
	ModID      string   `json:"mod_id"`
	Type       string   `json:"type"`
	Predicates []string `json:"predicates"`
}

type DependencyRecord struct {
	ProjectID string `json:"project_id,omitempty"`
	VersionID string `json:"version_id,omitempty"`
	Type      string `json:"type"`
}

type InstalledMod struct {
	ProjectID          string              `json:"project_id"`
	Slug               string              `json:"slug"`
	VersionID          string              `json:"version_id"`
	Version            string              `json:"version"`
	Filename           string              `json:"filename"`
	Hashes             map[string]string   `json:"hashes,omitempty"`
	Automatic          bool                `json:"automatic,omitempty"`
	Pinned             bool                `json:"pinned,omitempty"`
	Dependencies       []DependencyRecord  `json:"dependencies,omitempty"`
	FabricID           string              `json:"fabric_id,omitempty"`
	FabricVersion      string              `json:"fabric_version,omitempty"`
	FabricProvides     []string            `json:"fabric_provides,omitempty"`
	FabricRequirements []FabricRequirement `json:"fabric_requirements,omitempty"`
}

type Profile struct {
	Name             string         `json:"name"`
	SchemaVersion    int            `json:"schema_version,omitempty"`
	MinecraftVersion string         `json:"minecraft_version"`
	Loader           string         `json:"loader"`
	LoaderVersion    string         `json:"loader_version,omitempty"`
	GameDir          string         `json:"game_dir"`
	InstanceDir      string         `json:"instance_dir,omitempty"`
	Launcher         string         `json:"launcher,omitempty"`
	Mods             []InstalledMod `json:"mods"`
}

func (p *Profile) ModDir() string { return filepath.Join(p.GameDir, "mods") }

func (p *Profile) Index(projectID string) int {
	for i, mod := range p.Mods {
		if mod.ProjectID == projectID || strings.EqualFold(mod.Slug, projectID) {
			return i
		}
	}
	return -1
}

func Load(name string) (*Profile, error) {
	path, err := profilePath(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("profile %q does not exist (run 'mcpkg profile list'): %w", name, err)
	}
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if p.SchemaVersion > 3 {
		return nil, fmt.Errorf("profile %s has schema %d newer than supported schema 3", name, p.SchemaVersion)
	}
	if p.Name != name {
		return nil, errors.New("profile filename does not match stored name")
	}
	if err := Validate(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func Save(p *Profile) error {
	if err := Validate(p); err != nil {
		return err
	}
	path, err := profilePath(p.Name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	stored := *p
	stored.SchemaVersion = 3
	data, err := json.MarshalIndent(&stored, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return err
	}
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
	if err := os.Rename(temp.Name(), path); err != nil {
		return err
	}
	p.SchemaVersion = 3
	return nil
}

func Names() ([]string, error) {
	root, err := ConfigDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(root, "profiles"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".json")
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && ValidName(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

var ErrAmbiguousProfile = errors.New("multiple profiles available")

// ResolveName chooses a profile without mutating defaults or requiring discovery.
// An explicit name always wins. Without one, prefer default or the sole profile.
func ResolveName(name string) (string, error) {
	if name != "" {
		if !ValidName(name) {
			return "", fmt.Errorf("invalid profile name %q", name)
		}
		return name, nil
	}

	path, err := profilePath("default")
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return "default", nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check default profile: %w", err)
	}

	names, err := Names()
	if err != nil {
		return "", err
	}
	switch len(names) {
	case 0:
		return "", errors.New("no profiles configured; run 'mcpkg profile create' to create one")
	case 1:
		return names[0], nil
	default:
		return "", fmt.Errorf("%w (%s); choose one with --profile NAME (or 'mcpkg profile show NAME')", ErrAmbiguousProfile, strings.Join(names, ", "))
	}
}

func profilePath(name string) (string, error) {
	if !ValidName(name) {
		return "", fmt.Errorf("invalid profile name: %q", name)
	}
	root, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "profiles", name+".json"), nil
}

// CheckFresh avoids overwriting a configuration changed externally between
// its initial load and acquisition of the profile's mutation lock.
func CheckFresh(p *Profile) error {
	current, err := Load(p.Name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} // profile not yet persisted
	if err != nil {
		return err
	}
	if current.GameDir != p.GameDir || current.MinecraftVersion != p.MinecraftVersion ||
		current.Loader != p.Loader || !reflect.DeepEqual(current.Mods, p.Mods) {
		return errors.New("profile changed since it was loaded; reload before modifying mods")
	}
	return nil
}
