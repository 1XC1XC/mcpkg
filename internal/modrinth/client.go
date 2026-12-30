package modrinth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"mcpkg/internal/release"
)

const API = "https://api.modrinth.com/v2"

type ResponseError struct {
	StatusCode int
	Status     string
	Endpoint   string
}

func (e *ResponseError) Error() string { return fmt.Sprintf("Modrinth %s: %s", e.Endpoint, e.Status) }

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
	req.Header.Set("User-Agent", release.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &ResponseError{StatusCode: resp.StatusCode, Status: resp.Status, Endpoint: endpoint}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

type SearchOptions struct {
	Query, Game, Loader, Category, Sort string
	Limit, Offset                       int
}

type SearchResult struct {
	Hits      []SearchHit `json:"hits"`
	TotalHits int         `json:"total_hits"`
	Offset    int         `json:"offset"`
	Limit     int         `json:"limit"`
}

func (c *Client) Search(ctx context.Context, query string) ([]SearchHit, error) {
	result, err := c.SearchWithOptions(ctx, SearchOptions{Query: query, Limit: 15})
	return result.Hits, err
}

func (opts SearchOptions) Validate() error {
	if opts.Limit < 1 || opts.Limit > 100 || opts.Offset < 0 {
		return fmt.Errorf("search limit must be 1–100 and offset nonnegative")
	}
	if opts.Sort != "" && !slices.Contains(SearchSorts(), opts.Sort) {
		return fmt.Errorf("unknown search sort %q; choose %s", opts.Sort, strings.Join(SearchSorts(), ", "))
	}
	return nil
}

func SearchSorts() []string {
	return []string{"relevance", "downloads", "follows", "newest", "updated"}
}

func (c *Client) SearchWithOptions(ctx context.Context, opts SearchOptions) (SearchResult, error) {
	var result SearchResult
	if err := opts.Validate(); err != nil {
		return result, err
	}
	facets := [][]string{{"project_type:mod"}}
	for _, value := range []string{facet("versions", opts.Game), facet("categories", opts.Loader), facet("categories", opts.Category)} {
		if value != "" {
			facets = append(facets, []string{value})
		}
	}
	encoded, err := json.Marshal(facets)
	if err != nil {
		return result, err
	}
	values := url.Values{"query": {opts.Query}, "facets": {string(encoded)}, "limit": {fmt.Sprint(opts.Limit)}, "offset": {fmt.Sprint(opts.Offset)}}
	if opts.Sort != "" {
		values.Set("index", opts.Sort)
	}
	err = c.get(ctx, "/search?"+values.Encode(), &result)
	return result, err
}

func facet(key, value string) string {
	if value == "" {
		return ""
	}
	return key + ":" + value
}

func projectPath(id string) string { return url.PathEscape(strings.TrimSpace(id)) }
