package mods

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestRepairRestoresRenamedPinnedJar(t *testing.T) {
	p := savedTestProfile(t)
	body := fakeFabricJar(t, "sodium", "1")
	entry := sodiumPlan(body, "original.jar", "release-1", "1")[0]
	entry.Version.Files = []modrinth.File{entry.File}
	saved := entry.Installed()
	saved.Filename = "renamed.jar"
	saved.Pinned = true
	p.Mods = []profiles.InstalledMod{saved}
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	version, err := json.Marshal(entry.Version)
	if err != nil {
		t.Fatal(err)
	}
	client := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/v2/version/release-1" {
			t.Errorf("unexpected lookup %s", req.URL.Path)
		}
		return repairResponse(version), nil
	})}}
	prior := downloads
	t.Cleanup(func() { downloads = prior })
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != entry.File.URL {
			t.Errorf("unexpected download %s", req.URL)
		}
		return repairResponse(body), nil
	})}
	ctx := context.Background()
	target := filepath.Join(p.ModDir(), saved.Filename)
	for _, damage := range []string{"missing", "corrupt"} {
		t.Run(damage, func(t *testing.T) {
			if damage == "corrupt" {
				if err := os.WriteFile(target, []byte("damaged"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := RepairPlan(ctx, client, p)
			if err != nil || len(plan) != 1 {
				t.Fatalf("plan=%v error=%v", plan, err)
			}
			if err := Apply(ctx, p, plan); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, body) {
				t.Fatalf("unexpected repaired data: %v", err)
			}
			if len(p.Mods) != 1 || !p.Mods[0].Pinned || p.Mods[0].VersionID != saved.VersionID {
				t.Fatalf("repair changed the pinned release: %+v", p.Mods)
			}
		})
	}
	plan, err := RepairPlan(ctx, nil, p)
	if err != nil || len(plan) != 0 {
		t.Fatalf("healthy installation should need no lookup: %v %v", plan, err)
	}
}

func repairResponse(body []byte) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}
}
