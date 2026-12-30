package mods

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t(req)
}

func TestResolveRequiredDependency(t *testing.T) {
	responses := map[string]string{
		"/v2/project/main": `{"id":"p1","slug":"main","project_type":"mod"}`,
		"/v2/project/p2":   `{"id":"p2","slug":"required","project_type":"mod"}`,
		"/v2/version/v1":   `{"id":"v1","project_id":"p1","version_number":"1","game_versions":["1.21.1"],"loaders":["fabric"],"files":[{"filename":"main.jar"}],"dependencies":[{"project_id":"p2","version_id":"v2","dependency_type":"required"}]}`,
		"/v2/version/v2":   `{"id":"v2","project_id":"p2","version_number":"2","game_versions":["1.21.1"],"loaders":["fabric"],"files":[{"filename":"required.jar"}]}`,
	}
	client := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		body, ok := responses[req.URL.Path]
		if !ok {
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	p := &profiles.Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	plan, err := Resolve(context.Background(), client, p, []Request{{Project: "main", Version: "v1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].ProjectID != "p2" || plan[1].ProjectID != "p1" {
		t.Fatalf("expected dependency-first plan; got %+v", plan)
	}
}
