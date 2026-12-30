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
	Channel            string              `json:"channel,omitempty"`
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

// Registration describes a requested mod independently of its installed release.
type Registration struct {
	PinChannel      string `json:"pin_channel,omitempty"`
	ApprovedRelease string `json:"approved_release,omitempty"`
	PinLabel        string `json:"pin_label,omitempty"`
	ProjectID       string `json:"project_id"`
	Slug            string `json:"slug"`
	VersionID       string `json:"version_id,omitempty"`
	Adopt           bool   `json:"adopt,omitempty"`
}

const schemaVersion = 4

type Profile struct {
	persisted        bool
	Name             string         `json:"name"`
	SchemaVersion    int            `json:"schema_version,omitempty"`
	MinecraftVersion string         `json:"minecraft_version"`
	Loader           string         `json:"loader"`
	LoaderVersion    string         `json:"loader_version,omitempty"`
	GameDir          string         `json:"game_dir"`
	InstanceDir      string         `json:"instance_dir,omitempty"`
	Launcher         string         `json:"launcher,omitempty"`
	Registrations    []Registration `json:"registrations"`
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

func (p *Profile) RegistrationIndex(project string) int {
	for i, mod := range p.Registrations {
		if mod.ProjectID == project || strings.EqualFold(mod.Slug, project) {
			return i
		}
	}
	return -1
}

func (p *Profile) Constraint(project string) string {
	index := p.RegistrationIndex(project)
	if index < 0 {
		return ""
	}
	return p.Registrations[index].VersionID
}

func legacyRegistrations(mods []InstalledMod) []Registration {
	registrations := make([]Registration, 0, len(mods))
	for _, mod := range mods {
		if mod.Automatic && !mod.Pinned {
			continue
		}
		entry := Registration{ProjectID: mod.ProjectID, Slug: mod.Slug}
		if mod.Pinned {
			entry.VersionID = mod.VersionID
		}
		registrations = append(registrations, entry)
	}
	return registrations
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
	if p.SchemaVersion < schemaVersion {
		p.Registrations = legacyRegistrations(p.Mods)
	}
	if p.Name != name {
		return nil, errors.New("profile filename does not match stored name")
	}
	if err := Validate(&p); err != nil {
		return nil, err
	}
	p.persisted = true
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
	stored := *p
	stored.SchemaVersion = schemaVersion
	if stored.Registrations == nil {
		stored.Registrations = legacyRegistrations(p.Mods)
	}
	data, err := json.MarshalIndent(&stored, "", "  ")
	if err != nil {
		return err
	}
	if err := writeConfig(path, data); err != nil {
		return err
	}
	p.SchemaVersion = schemaVersion
	p.persisted = true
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
	if errors.Is(err, os.ErrNotExist) && !p.persisted {
		return nil
	}
	if err != nil {
		return err
	}
	if current.GameDir != p.GameDir || current.MinecraftVersion != p.MinecraftVersion ||
		current.Loader != p.Loader || current.LoaderVersion != p.LoaderVersion ||
		current.InstanceDir != p.InstanceDir || current.Launcher != p.Launcher || !reflect.DeepEqual(current.Mods, p.Mods) || !sameRegistrations(current, p) {
		return errors.New("profile changed since it was loaded; reload before modifying mods")
	}
	return nil
}

func sameRegistrations(current, prior *Profile) bool {
	entries := prior.Registrations
	if entries == nil {
		entries = legacyRegistrations(prior.Mods)
	}
	return reflect.DeepEqual(current.Registrations, entries)
}
