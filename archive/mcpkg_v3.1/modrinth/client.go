package modrinth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const API = "https://api.modrinth.com/v2"

type Client struct {
	HTTP *http.Client
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 25 * time.Second}}
}

func (c *Client) get(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mcpkg/0.3.0 (Minecraft mod manager)")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Modrinth %s: %s", endpoint, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func (c *Client) Search(ctx context.Context, query string) ([]Project, error) {
	facets := `[["project_type:mod"]]`
	endpoint := "/search?query=" + url.QueryEscape(query) + "&facets=" + url.QueryEscape(facets) + "&limit=15"
	var result struct {
		Hits []Project `json:"hits"`
	}
	err := c.get(ctx, endpoint, &result)
	return result.Hits, err
}

func projectPath(id string) string { return url.PathEscape(strings.TrimSpace(id)) }
