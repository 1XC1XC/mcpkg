package mods

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func sodiumPlan(body []byte, filename, versionID, release string) []Planned {
	checksum := sha512.Sum512(body)
	return []Planned{{
		ProjectID: "sodiumID", Slug: "sodium", Explicit: true,
		Version: modrinth.Version{
			ID: versionID, ProjectID: "sodiumID", VersionNumber: release,
			GameVersions: []string{"26.3"}, Loaders: []string{"fabric"},
		},
		File: modrinth.File{
			Filename: filename, URL: "https://cdn.modrinth.com/data/test.jar",
			Hashes: map[string]string{"sha512": hex.EncodeToString(checksum[:])},
		},
	}}
}

func savedTestProfile(t *testing.T) *profiles.Profile {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnmanagedJarRequiresExplicitVerifiedAdoption(t *testing.T) {
	p := savedTestProfile(t)
	body := fakeFabricJar(t, "sodium", "0.9.2+mc26.3")
	filename := "sodium-fabric-0.9.2+mc26.3.jar"
	path := filepath.Join(p.ModDir(), filename)
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	plan := sodiumPlan(body, filename, "release-092", "0.9.2+mc26.3")
	ready := 0
	callback := func() error { ready++; return nil }

	err := ApplyWithOptions(context.Background(), p, plan, ApplyOptions{Ready: callback})
	if err == nil || !strings.Contains(err.Error(), "unmanaged") || ready != 0 {
		t.Fatalf("expected protected collision before plan rendering: %v, ready %d", err, ready)
	}
	if len(p.Mods) != 0 {
		t.Fatalf("unapproved adoption modified profile: %+v", p.Mods)
	}

	err = ApplyWithOptions(context.Background(), p, plan, ApplyOptions{AdoptExisting: true, Ready: callback})
	if err != nil || ready != 1 {
		t.Fatalf("verified adoption failed: %v, ready %d", err, ready)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(unchanged, body) {
		t.Fatalf("adopted JAR unexpectedly changed: %v", err)
	}
	persisted, err := profiles.Load(p.Name)
	if err != nil || len(persisted.Mods) != 1 || persisted.Mods[0].VersionID != "release-092" {
		t.Fatalf("adoption not persisted: %+v / %v", persisted, err)
	}
}

func TestAdoptionRejectsMismatchedHashWithoutOverwrite(t *testing.T) {
	p := savedTestProfile(t)
	old := fakeFabricJar(t, "sodium", "0.9.2")
	path := filepath.Join(p.ModDir(), "sodium.jar")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	plan := sodiumPlan(fakeFabricJar(t, "sodium", "0.9.3"), "sodium.jar", "new", "0.9.3")
	ready := false
	err := ApplyWithOptions(context.Background(), p, plan, ApplyOptions{AdoptExisting: true, Ready: func() error { ready = true; return nil }})
	if err == nil || !strings.Contains(err.Error(), "differs") || ready {
		t.Fatalf("mismatched hash must fail during preflight: %v", err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, old) || len(p.Mods) != 0 {
		t.Fatalf("mismatched adoption modified files or profile: %+v, %v", p.Mods, err)
	}
}

func TestUnmanagedSameFabricIDBlocksDuplicateInstall(t *testing.T) {
	p := savedTestProfile(t)
	old := fakeFabricJar(t, "sodium", "0.9.2")
	path := filepath.Join(p.ModDir(), "sodium-old.jar")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	newJar := fakeFabricJar(t, "sodium", "0.9.3")
	plan := sodiumPlan(newJar, "sodium-new.jar", "new", "0.9.3")
	before := downloads
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(newJar)), Header: make(http.Header)}, nil
	})}
	defer func() { downloads = before }()
	ready := false
	err := ApplyWithOptions(context.Background(), p, plan, ApplyOptions{Ready: func() error { ready = true; return nil }})
	if err == nil || !strings.Contains(err.Error(), "unmanaged JAR sodium-old.jar") || ready {
		t.Fatalf("unmanaged duplicate should block precommit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.ModDir(), "sodium-new.jar")); !os.IsNotExist(err) {
		t.Fatalf("new duplicate was installed: %v", err)
	}
	remaining, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(remaining, old) || len(p.Mods) != 0 {
		t.Fatalf("existing jar or manifest modified: %+v, %v", p.Mods, err)
	}
}

func TestFailedAdoptionPersistenceKeepsUnmanagedFile(t *testing.T) {
	p := savedTestProfile(t)
	jar := fakeFabricJar(t, "sodium", "0.9.2")
	path := filepath.Join(p.ModDir(), "sodium.jar")
	if err := os.WriteFile(path, jar, 0600); err != nil {
		t.Fatal(err)
	}
	original := persistProfile
	persistProfile = func(*profiles.Profile) error { return io.ErrClosedPipe }
	defer func() { persistProfile = original }()
	err := ApplyWithOptions(context.Background(), p, sodiumPlan(jar, "sodium.jar", "s-old", "0.9.2"), ApplyOptions{AdoptExisting: true})
	if err == nil || len(p.Mods) != 0 {
		t.Fatalf("failed manifest write incorrectly adopted file: %+v / %v", p.Mods, err)
	}
	content, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(content, jar) {
		t.Fatalf("adoption failure changed existing data: %v", err)
	}
}
