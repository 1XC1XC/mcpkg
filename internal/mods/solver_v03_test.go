package mods

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestResolverBacktracksAgainstOtherManagedMods(t *testing.T) {
	responses := map[string]string{
		"/v2/project/sodium":           `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`,
		"/v2/project/irisID":           `{"id":"irisID","slug":"iris","project_type":"mod"}`,
		"/v2/project/sodiumID":         `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`,
		"/v2/version/s-old":            `{"id":"s-old","project_id":"sodiumID","version_number":"0.9.2","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"sodium-old.jar"}]}`,
		"/v2/version/i-old":            `{"id":"i-old","project_id":"irisID","version_number":"1.11.7","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"iris-old.jar"}]}`,
		"/v2/project/irisID/version":   `[{"id":"i-new","project_id":"irisID","version_number":"1.12.1","version_type":"release","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"iris-new.jar"}]},{"id":"i-old","project_id":"irisID","version_number":"1.11.7","version_type":"release","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"iris-old.jar"}]}]`,
		"/v2/project/sodiumID/version": `[{"id":"s-new","project_id":"sodiumID","version_number":"0.9.3","version_type":"release","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"sodium-new.jar"}],"dependencies":[{"project_id":"irisID","version_id":"i-old","dependency_type":"incompatible"}]},{"id":"s-old","project_id":"sodiumID","version_number":"0.9.2","version_type":"release","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"sodium-old.jar"}]}]`,
	}
	client := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		body, ok := responses[req.URL.Path]
		if !ok {
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir(), Mods: []profiles.InstalledMod{
		{ProjectID: "irisID", Slug: "iris", VersionID: "i-old", Filename: "iris-old.jar"},
		{ProjectID: "sodiumID", Slug: "sodium", VersionID: "s-old", Filename: "sodium-old.jar"},
	}}
	plan, err := Resolve(context.Background(), client, p, []Request{{Project: "sodium"}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, entry := range plan {
		got[entry.ProjectID] = entry.Version.ID
	}
	if got["sodiumID"] != "s-new" || got["irisID"] != "i-new" {
		t.Fatalf("expected joint upgrade instead of false conflict: %+v", got)
	}
	p.Mods[0].Pinned = true
	plan, err = Resolve(context.Background(), client, p, []Request{{Project: "sodium"}})
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]string{}
	for _, entry := range plan {
		got[entry.ProjectID] = entry.Version.ID
	}
	if got["sodiumID"] != "s-old" || got["irisID"] != "i-old" {
		t.Fatalf("pin not respected: %+v", got)
	}
}

func fakeFabricJar(t *testing.T, id, version string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	f, err := w.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(f, `{"id":"`+id+`","version":"`+version+`"}`)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestApplyRecoversWhenProfileSaveFails(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir(), Mods: []profiles.InstalledMod{{ProjectID: "sodiumID", Slug: "sodium", VersionID: "s-old", Version: "0.9.2", Filename: "sodium.jar"}}}
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	beforePersist := persistProfile
	persistProfile = func(*profiles.Profile) error { return errors.New("simulated manifest persistence failure") }
	defer func() { persistProfile = beforePersist }()
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(p.ModDir(), "sodium.jar")
	if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	body := fakeFabricJar(t, "sodium", "0.9.3")
	hash := sha512.Sum512(body)
	file := modrinth.File{URL: "https://cdn.modrinth.com/data/new.jar", Filename: "sodium.jar", Hashes: map[string]string{"sha512": hex.EncodeToString(hash[:])}}
	before := downloads
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
	})}
	defer func() { downloads = before }()
	plan := []Planned{{ProjectID: "sodiumID", Slug: "sodium", File: file, Version: modrinth.Version{ID: "s-new", ProjectID: "sodiumID", VersionNumber: "0.9.3", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}}, Explicit: true}}
	err := Apply(context.Background(), p, plan)
	if err == nil {
		t.Fatal("profile save was expected to fail")
	}
	stored, err := os.ReadFile(original)
	if err != nil || string(stored) != "original" {
		t.Fatalf("existing jar lost: %q, %v", stored, err)
	}
	if p.Mods[0].VersionID != "s-old" {
		t.Fatalf("profile mutated after failed save: %+v", p.Mods)
	}
}

func TestOrphans(t *testing.T) {
	p := &profiles.Profile{Mods: []profiles.InstalledMod{
		{ProjectID: "iris", VersionID: "i", Dependencies: []profiles.DependencyRecord{{ProjectID: "sodium", Type: "required"}}},
		{ProjectID: "sodium", VersionID: "s", Automatic: true},
		{ProjectID: "unrelated", VersionID: "u", Automatic: true},
	}}
	orphans := Orphans(p)
	if len(orphans) != 1 || orphans[0].ProjectID != "unrelated" {
		t.Fatalf("orphans: %+v", orphans)
	}
}
