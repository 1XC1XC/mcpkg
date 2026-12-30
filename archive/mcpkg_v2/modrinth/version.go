package modrinth

import (
	"context"
	"errors"
	"net/url"
	"slices"
)

type Dependency struct {
	ProjectID string `json:"project_id"`
	VersionID string `json:"version_id"`
	Type      string `json:"dependency_type"`
}

type File struct {
	URL      string            `json:"url"`
	Filename string            `json:"filename"`
	Primary  bool              `json:"primary"`
	Hashes   map[string]string `json:"hashes"`
}

type Version struct {
	ID            string       `json:"id"`
	ProjectID     string       `json:"project_id"`
	VersionNumber string       `json:"version_number"`
	GameVersions  []string     `json:"game_versions"`
	Loaders       []string     `json:"loaders"`
	VersionType   string       `json:"version_type"`
	Files         []File       `json:"files"`
	Dependencies  []Dependency `json:"dependencies"`
}

func (v Version) Compatible(game, loader string) bool {
	return slices.Contains(v.GameVersions, game) && slices.Contains(v.Loaders, loader)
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
	endpoint := "/project/" + projectPath(project) + "/version?game_versions=" + url.QueryEscape(`["`+game+`"]`) + "&loaders=" + url.QueryEscape(`["`+loader+`"]`)
	var versions []Version
	err := c.get(ctx, endpoint, &versions)
	return versions, err
}

// Latest returns the first release matching the profile, then a beta or alpha.
func (c *Client) Latest(ctx context.Context, project, game, loader string) (Version, error) {
	versions, err := c.Versions(ctx, project, game, loader)
	if err != nil {
		return Version{}, err
	}
	for _, version := range versions {
		if version.Compatible(game, loader) && version.VersionType == "release" {
			return version, nil
		}
	}
	for _, version := range versions {
		if version.Compatible(game, loader) {
			return version, nil
		}
	}
	return Version{}, ErrNoCompatibleVersion
}

var ErrNoCompatibleVersion = errors.New("no compatible Modrinth version")
