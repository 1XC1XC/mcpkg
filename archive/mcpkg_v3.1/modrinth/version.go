package modrinth

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
)

type Dependency struct {
	ProjectID string `json:"project_id"`
	VersionID string `json:"version_id"`
	Type      string `json:"dependency_type"`
	FileName  string `json:"file_name"`
}

type File struct {
	URL      string            `json:"url"`
	Filename string            `json:"filename"`
	Primary  bool              `json:"primary"`
	Size     int64             `json:"size"`
	Hashes   map[string]string `json:"hashes"`
}

type Version struct {
	ID            string       `json:"id"`
	ProjectID     string       `json:"project_id"`
	VersionNumber string       `json:"version_number"`
	GameVersions  []string     `json:"game_versions"`
	Loaders       []string     `json:"loaders"`
	VersionType   string       `json:"version_type"`
	DatePublished string       `json:"date_published"`
	Files         []File       `json:"files"`
	Dependencies  []Dependency `json:"dependencies"`
}

// Compatibility describes the evidence exposed by a Modrinth release.
// The v2 API does not directly declare a minimum Fabric Loader version.
type Compatibility string

const (
	Compatible   Compatibility = "compatible"
	Incompatible Compatibility = "incompatible"
	Undetermined Compatibility = "undetermined"
)

func (v Version) Assess(game, loader string) Compatibility {
	if len(v.GameVersions) > 0 && !slices.Contains(v.GameVersions, game) {
		return Incompatible
	}
	if len(v.Loaders) > 0 && !slices.Contains(v.Loaders, loader) {
		return Incompatible
	}
	if len(v.GameVersions) == 0 || len(v.Loaders) == 0 {
		return Undetermined
	}
	return Compatible
}

func (v Version) Compatible(game, loader string) bool {
	return v.Assess(game, loader) == Compatible
}

func (v Version) PrimaryFile() (File, bool) {
	for _, file := range v.Files {
		if file.Primary {
			return file, true
		}
	}
	if len(v.Files) > 0 {
		return v.Files[0], true
	}
	return File{}, false
}

func (c *Client) Version(ctx context.Context, id string) (Version, error) {
	var result Version
	err := c.get(ctx, "/version/"+projectPath(id), &result)
	return result, err
}

func (c *Client) Versions(ctx context.Context, project, game, loader string) ([]Version, error) {
	values := url.Values{}
	if game != "" {
		values.Set("game_versions", `["`+game+`"]`)
	}
	if loader != "" {
		values.Set("loaders", `["`+loader+`"]`)
	}
	endpoint := "/project/" + projectPath(project) + "/version"
	if len(values) != 0 {
		endpoint += "?" + values.Encode()
	}
	var versions []Version
	err := c.get(ctx, endpoint, &versions)
	return versions, err
}

// Latest accepts only a compatible stable release for ordinary automatic selection.
func StableVersions(versions []Version, game, loader string) []Version {
	stable := make([]Version, 0, len(versions))
	for _, v := range versions {
		if v.VersionType == "release" && v.Assess(game, loader) == Compatible {
			stable = append(stable, v)
		}
	}
	sort.SliceStable(stable, func(i, j int) bool { return stable[i].DatePublished > stable[j].DatePublished })
	return stable
}

func (c *Client) Latest(ctx context.Context, project, game, loader string) (Version, error) {
	versions, err := c.Versions(ctx, project, game, loader)
	if err != nil {
		return Version{}, err
	}
	stable := StableVersions(versions, game, loader)
	if len(stable) > 0 {
		return stable[0], nil
	}
	for _, v := range versions {
		if v.Assess(game, loader) == Undetermined {
			return Version{}, ErrUndeterminedCompatibility
		}
	}
	return Version{}, ErrNoCompatibleVersion
}

var ErrNoCompatibleVersion = errors.New("no compatible stable Modrinth release; select a prerelease explicitly with NAME@VERSION")

var ErrUndeterminedCompatibility = errors.New("Modrinth release metadata is insufficient to confirm compatibility")
