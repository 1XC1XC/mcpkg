package modrinth

import (
	"context"
)

type Project struct {
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ProjectType string `json:"project_type"`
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
