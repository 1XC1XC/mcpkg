package mods

import (
	"os"
	"path/filepath"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestValidatePlan(t *testing.T) {
	p := &profiles.Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	version := modrinth.Version{ID: "version", GameVersions: []string{"1.21.1"}, Loaders: []string{"fabric"}}
	plan := []Planned{{ProjectID: "one", File: modrinth.File{Filename: "mod.jar"}, Version: version}}
	if err := ValidatePlan(p, plan); err != nil {
		t.Fatal(err)
	}
	plan[0].File.Filename = "../mod.jar"
	if err := ValidatePlan(p, plan); err == nil {
		t.Fatal("expected unsafe filename to fail")
	}
	plan[0].File.Filename = "mod.jar"
	plan[0].Version.Loaders = []string{"forge"}
	if err := ValidatePlan(p, plan); err == nil {
		t.Fatal("expected incompatible loader to fail")
	}
}

func TestMissingJarTriggersChange(t *testing.T) {
	p := &profiles.Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir(), Mods: []profiles.InstalledMod{{ProjectID: "one", VersionID: "version", Filename: "mod.jar"}}}
	version := modrinth.Version{ID: "version", GameVersions: []string{"1.21.1"}, Loaders: []string{"fabric"}}
	plan := []Planned{{ProjectID: "one", File: modrinth.File{Filename: "mod.jar"}, Version: version}}
	if !HasChanges(p, plan) {
		t.Fatal("missing jar should require download")
	}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.ModDir(), "mod.jar"), []byte("jar"), 0644); err != nil {
		t.Fatal(err)
	}
	if HasChanges(p, plan) {
		t.Fatal("matching installed jar should be unchanged")
	}
}
