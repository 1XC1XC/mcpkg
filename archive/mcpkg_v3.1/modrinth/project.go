package modrinth

import "context"

// Project fields are direct Modrinth API values. Optional counts use pointers
// so an absent API field cannot be misreported as a measured zero.
type Project struct {
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ProjectType string `json:"project_type"`
	Downloads   *int64 `json:"downloads"`
	Followers   *int64 `json:"followers"`
	Published   string `json:"published"`
	Updated     string `json:"updated"`
	License     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"license"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	ClientSide   string   `json:"client_side"`
	ServerSide   string   `json:"server_side"`
}

type TeamMember struct {
	Role     string `json:"role"`
	Accepted bool   `json:"accepted"`
	User     struct {
		Username string `json:"username"`
	} `json:"user"`
}

func (p Project) Identifier() string {
	if p.ProjectID != "" {
		return p.ProjectID
	}
	return p.ID
}

func (c *Client) Project(ctx context.Context, id string) (Project, error) {
	var result Project
	err := c.get(ctx, "/project/"+projectPath(id), &result)
	return result, err
}

func (c *Client) ProjectMembers(ctx context.Context, id string) ([]TeamMember, error) {
	var members []TeamMember
	err := c.get(ctx, "/project/"+projectPath(id)+"/members", &members)
	return members, err
}
