package modrinth

import (
	"context"
	"encoding/json"
	"net/url"
)

// Project fields are direct Modrinth API values. Optional counts use pointers
// so an absent API field cannot be misreported as a measured zero.
type Project struct {
	ID                   string   `json:"id"`
	ProjectID            string   `json:"project_id"`
	Slug                 string   `json:"slug"`
	Title                string   `json:"title"`
	Description          string   `json:"description"`
	Body                 string   `json:"body"`
	Status               string   `json:"status"`
	Categories           []string `json:"categories"`
	AdditionalCategories []string `json:"additional_categories"`
	SourceURL            string   `json:"source_url"`
	IssuesURL            string   `json:"issues_url"`
	WikiURL              string   `json:"wiki_url"`
	DiscordURL           string   `json:"discord_url"`
	IconURL              string   `json:"icon_url"`
	Environment          []string `json:"environment"`
	DisclosureTypes      []string `json:"disclosure_types"`
	DonationURLs         []struct {
		Platform string `json:"platform"`
		URL      string `json:"url"`
	} `json:"donation_urls"`
	Versions    []string `json:"versions"`
	ProjectType string   `json:"project_type"`
	Downloads   *int64   `json:"downloads"`
	Followers   *int64   `json:"followers"`
	Published   string   `json:"published"`
	Updated     string   `json:"updated"`
	License     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"license"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	ClientSide   string   `json:"client_side"`
	ServerSide   string   `json:"server_side"`
}

// Search responses have a scalar license and Minecraft version list rather
// than a nested license object and a list of release IDs.
type SearchHit struct {
	ProjectID    string   `json:"project_id"`
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	Downloads    *int64   `json:"downloads"`
	Follows      *int64   `json:"follows"`
	License      string   `json:"license"`
	Categories   []string `json:"categories"`
	GameVersions []string `json:"versions"`
	Environment  []string `json:"environment"`
	Updated      string   `json:"date_modified"`
}

type TeamMember struct {
	Role     string `json:"role"`
	Accepted *bool  `json:"accepted"`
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

// Projects resolves public dependency identities in batches.
func (c *Client) Projects(ctx context.Context, ids []string) ([]Project, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	var list []Project
	err = c.get(ctx, "/projects?"+url.Values{"ids": {string(encoded)}}.Encode(), &list)
	return list, err
}
