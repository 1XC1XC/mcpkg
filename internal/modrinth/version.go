package modrinth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strings"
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
	Name          string       `json:"name"`
	Changelog     string       `json:"changelog"`
	ChangelogURL  string       `json:"changelog_url"`
	Downloads     *int64       `json:"downloads"`
	Featured      bool         `json:"featured"`
	Status        string       `json:"status"`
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
		encoded, _ := json.Marshal([]string{game})
		values.Set("game_versions", string(encoded))
	}
	if loader != "" {
		encoded, _ := json.Marshal([]string{loader})
		values.Set("loaders", string(encoded))
	}
	endpoint := "/project/" + projectPath(project) + "/version"
	if len(values) != 0 {
		endpoint += "?" + values.Encode()
	}
	var versions []Version
	err := c.get(ctx, endpoint, &versions)
	return versions, err
}

// StableVersions returns the stable-only view used by release listings.
func StableVersions(versions []Version, game, loader string) []Version {
	stable := make([]Version, 0, len(versions))
	for _, v := range versions {
		if v.stableFor(game, loader) {
			stable = append(stable, v)
		}
	}
	sort.SliceStable(stable, func(i, j int) bool { return stable[i].DatePublished > stable[j].DatePublished })
	return stable
}

func (v Version) stableFor(game, loader string) bool {
	return v.VersionType == "release" && v.Compatible(game, loader)
}

// LatestStable finds the newest compatible stable release without sorting the list.
func LatestStable(versions []Version, game, loader string) (Version, bool) {
	var latest Version
	found := false
	for _, version := range versions {
		if version.stableFor(game, loader) && (!found || version.DatePublished > latest.DatePublished) {
			latest, found = version, true
		}
	}
	return latest, found
}

// ChannelRank orders the channels eligible for automatic selection.
func (v Version) ChannelRank() int {
	switch v.VersionType {
	case "release":
		return 0
	case "beta":
		return 1
	case "alpha":
		return 2
	default:
		return 3
	}
}

func (v Version) AutomaticChannel() bool { return v.ChannelRank() < 3 }

func ComparePreferred(left, right Version) int {
	if order := cmp.Compare(left.ChannelRank(), right.ChannelRank()); order != 0 {
		return order
	}
	return strings.Compare(right.DatePublished, left.DatePublished)
}

// PreferredVersion mirrors automatic candidate ordering before dependency
// checks. An artifact and explicit target match are required.
func PreferredVersion(versions []Version, project, game, loader string) (Version, bool) {
	var preferred Version
	found := false
	for _, v := range versions {
		if (project != "" && v.ProjectID != project) || !v.AutomaticChannel() || !v.Compatible(game, loader) || len(v.Files) == 0 {
			continue
		}
		if !found || ComparePreferred(v, preferred) < 0 {
			preferred, found = v, true
		}
	}
	return preferred, found
}

func (c *Client) Latest(ctx context.Context, project, game, loader string) (Version, error) {
	versions, err := c.Versions(ctx, project, game, loader)
	if err != nil {
		return Version{}, err
	}
	if preferred, found := PreferredVersion(versions, "", game, loader); found {
		return preferred, nil
	}
	for _, v := range versions {
		if v.Assess(game, loader) == Undetermined {
			return Version{}, ErrUndeterminedCompatibility
		}
	}
	return Version{}, ErrNoCompatibleVersion
}

var ErrNoCompatibleVersion = errors.New("no downloadable Modrinth release marked compatible on the stable, beta, or alpha channels")

var ErrUndeterminedCompatibility = errors.New("Modrinth release metadata is insufficient to confirm compatibility")
