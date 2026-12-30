package mods

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func writeFabricJar(t *testing.T, path, body string) {
	t.Helper()
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	member, err := z.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(member, body); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestStagingRejectsRealWorldIrisSodium26_3Constraint(t *testing.T) {
	game := t.TempDir()
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: game, Mods: []profiles.InstalledMod{
		{ProjectID: "irisID", Slug: "iris", VersionID: "vTN4NRGW", Filename: "iris.jar"},
		{ProjectID: "sodiumID", Slug: "sodium", VersionID: "bAZQdGpg", Filename: "sodium.jar"},
	}}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	writeFabricJar(t, filepath.Join(p.ModDir(), "iris.jar"), `{"id":"iris","version":"1.11.7+mc26.3","depends":{"sodium":"0.9.x"}}`)
	writeFabricJar(t, filepath.Join(p.ModDir(), "sodium.jar"), `{"id":"sodium","version":"0.9.2+mc26.3"}`)
	stage := t.TempDir()
	writeFabricJar(t, filepath.Join(stage, "sodium-0.9.3.jar"), `{"id":"sodium","version":"0.9.3+mc26.3","breaks":{"iris":"<=1.12.0"}}`)
	plan := []Planned{
		{ProjectID: "irisID", Slug: "iris", File: modrinth.File{Filename: "iris.jar"}, Version: modrinth.Version{ID: "vTN4NRGW", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}}},
		{ProjectID: "sodiumID", Slug: "sodium", File: modrinth.File{Filename: "sodium-0.9.3.jar"}, Version: modrinth.Version{ID: "tFcTKXDx", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}}},
	}
	_, err := InspectFabric(p, plan, stage)
	var conflict *FabricConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("expected Fabric conflict, got %v", err)
	}
	if conflict.ProjectID != "sodiumID" || conflict.VersionID != "tFcTKXDx" {
		t.Fatalf("wrong conflicting release: %+v", conflict)
	}
}

func TestSodium26_3WildcardAcceptsBaseMinecraft(t *testing.T) {
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}
	plan := []Planned{{
		ProjectID: "sodiumID", Slug: "sodium",
		File:    modrinth.File{Filename: "sodium.jar"},
		Version: modrinth.Version{ID: "tFcTKXDx", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}},
	}}
	stage := t.TempDir()
	writeFabricJar(t, filepath.Join(stage, "sodium.jar"), `{"id":"sodium","version":"0.9.3+mc26.3","depends":{"minecraft":["26.3.x"]}}`)
	metadata, err := InspectFabric(p, plan, stage)
	if err != nil {
		t.Fatalf("valid base release was wrongly excluded: %v", err)
	}
	if metadata["sodiumID"].Version != "0.9.3+mc26.3" {
		t.Fatalf("staged version metadata missing: %+v", metadata)
	}
}
