package modrinth

import "context"

type GameVersion struct {
	Version string `json:"version"`
	Type    string `json:"version_type"`
}

func (c *Client) GameVersions(ctx context.Context) ([]GameVersion, error) {
	var versions []GameVersion
	err := c.get(ctx, "/tag/game_version", &versions)
	return versions, err
}
