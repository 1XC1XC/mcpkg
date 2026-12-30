package mods

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func releaseFixtureClient(t *testing.T, data map[string]string) *modrinth.Client {
	t.Helper()
	return &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		body, ok := data[req.URL.Path]
		if !ok {
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
}

func TestAutoSelectsStableButExplicitPrereleaseAllowed(t *testing.T) {
	versions := `[
	{"id":"beta","project_id":"sodiumID","version_number":"mc26.3-0.9.4-beta.2-fabric","version_type":"beta","date_published":"2026-11-24T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"b.jar"}]},
	{"id":"stable","project_id":"sodiumID","version_number":"mc26.3-0.9.3-fabric","version_type":"release","date_published":"2026-11-21T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"s.jar"}]},
	{"id":"old","project_id":"sodiumID","version_number":"mc26.3-0.9.2-fabric","version_type":"release","date_published":"2026-09-15T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"o.jar"}]}]`
	client := releaseFixtureClient(t, map[string]string{
		"/v2/project/sodium":           `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`,
		"/v2/project/sodiumID":         `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`,
		"/v2/project/sodiumID/version": versions,
	})
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}
	for _, check := range []struct{ req, want string }{
		{"", "stable"}, {"0.9.2", "old"}, {"0.9.4-beta.2", "beta"}, {"mc26.3-0.9.4-beta.2-fabric", "beta"},
	} {
		plan, err := Resolve(context.Background(), client, p, []Request{{Project: "sodium", Version: check.req}})
		if err != nil {
			t.Fatalf("version %q: %v", check.req, err)
		}
		if len(plan) != 1 || plan[0].Version.ID != check.want {
			t.Errorf("version %q: %+v", check.req, plan)
		}
	}
}

func TestUpdatePreservesNewerInstalledBeta(t *testing.T) {
	client := releaseFixtureClient(t, map[string]string{
		"/v2/project/sodiumID":         `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`,
		"/v2/version/beta":             `{"id":"beta","project_id":"sodiumID","version_number":"mc26.3-0.9.4-beta.2-fabric","version_type":"beta","date_published":"2026-11-24T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"beta.jar"}]}`,
		"/v2/project/sodiumID/version": `[{"id":"stable","project_id":"sodiumID","version_number":"mc26.3-0.9.3-fabric","version_type":"release","date_published":"2026-11-21T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"stable.jar"}]}]`,
	})
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir(), Mods: []profiles.InstalledMod{{ProjectID: "sodiumID", Slug: "sodium", VersionID: "beta", Filename: "beta.jar"}}}
	plan, err := Resolve(context.Background(), client, p, []Request{{Project: "sodiumID"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 1 || plan[0].Version.ID != "beta" {
		t.Fatalf("beta downgraded: %+v", plan)
	}
}

func TestInventoryDetectsUnmanagedAndDuplicates(t *testing.T) {
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.jar", "two.jar"} {
		if err := os.WriteFile(filepath.Join(p.ModDir(), name), fakeFabricJar(t, "sodium", "0.9.2"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	items, err := Inventory(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Status != "conflicting" || items[1].Status != "conflicting" {
		t.Fatalf("duplicates: %+v", items)
	}
	if len(p.Mods) != 0 {
		t.Fatal("inventory adopted unmanaged files")
	}
}

func TestAdoptIdenticalLocalJarWithoutDownloading(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := &profiles.Profile{Name: "adopt", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	body := fakeFabricJar(t, "sodium", "0.9.2")
	filename := "sodium-existing.jar"
	if err := os.WriteFile(filepath.Join(p.ModDir(), filename), body, 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha1.Sum(body)
	plan := []Planned{{ProjectID: "sodiumID", Slug: "sodium", Version: modrinth.Version{ID: "release", ProjectID: "sodiumID", VersionNumber: "0.9.2", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}}, File: modrinth.File{Filename: "sodium-canonical.jar", URL: "https://cdn.modrinth.com/unused", Hashes: map[string]string{"sha1": hex.EncodeToString(hash[:])}}, Explicit: true}}
	previous := downloads
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("unexpected download: %s", req.URL)
	})}
	defer func() { downloads = previous }()
	if err := ApplyWithOptions(context.Background(), p, plan, ApplyOptions{AdoptExisting: true}); err != nil {
		t.Fatal(err)
	}
	if len(p.Mods) != 1 || p.Mods[0].Filename != filename {
		t.Fatalf("adoption mismatch: %+v", p.Mods)
	}
	stored, err := os.ReadFile(filepath.Join(p.ModDir(), filename))
	if err != nil || !bytes.Equal(stored, body) {
		t.Fatalf("jar changed: %v", err)
	}
}

func TestCannotRemoveRequiredManagedDependency(t *testing.T) {
	p := &profiles.Profile{Mods: []profiles.InstalledMod{
		{ProjectID: "iris", Slug: "iris", VersionID: "i", Dependencies: []profiles.DependencyRecord{{ProjectID: "sodium", Type: "required"}}},
		{ProjectID: "sodium", Slug: "sodium", VersionID: "s", Automatic: true},
	}}
	if err := ValidateRemoval(p, "sodium"); err == nil {
		t.Fatal("required mod removed")
	}
	if err := ValidateRemoval(p, "iris"); err != nil {
		t.Fatal(err)
	}
}
