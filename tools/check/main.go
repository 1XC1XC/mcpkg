// Package main provides a standalone, dependency-free release check. It is not
// linked into mcpkg, and does not depend on Go's *_test.go convention.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
	"mcpkg/internal/release"
)

type check struct {
	name string
	run  func() error
}
type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func main() {
	cli := flag.String("cli", "", "Optional mcpkg binary path or executable name for CLI checks")
	flag.Parse()
	if err := run(*cli); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(binary string) error {
	if binary != "" {
		path, err := exec.LookPath(binary)
		if err != nil {
			return err
		}
		binary, err = filepath.Abs(path)
		if err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp("", "mcpkg-check-")
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		if complete {
			_ = os.RemoveAll(dir)
		} else {
			fmt.Fprintln(os.Stderr, "Diagnostic workspace preserved:", dir)
		}
	}()
	if err := os.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config")); err != nil {
		return err
	}
	if err := os.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state")); err != nil {
		return err
	}
	if err := os.Setenv("HOME", filepath.Join(dir, "home")); err != nil {
		return err
	}
	cases := []check{
		{"profile lifecycle and stale-write guard", func() error { return lifecycle(dir) }},
		{"launcher metadata refresh and migration guard", func() error { return refresh(dir) }},
		{"stable release and Fabric wildcard semantics", releaseSelection},
		{"Modrinth search schema, facets and pagination", searchSchema},
		{"changed JAR protection and physical inventory", func() error { return changedJar(dir) }},
	}
	if binary != "" {
		cases = append(cases, check{"CLI execution outside the source directory", func() error { return cliCheck(dir, binary) }})
	}
	for _, c := range cases {
		if err := c.run(); err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		fmt.Println("PASS:", c.name)
	}
	complete = true
	fmt.Printf("%d checks passed (mcpkg %s)\n", len(cases), release.Version)
	if binary == "" {
		fmt.Println("CLI check not requested; run ./check.sh --cli ./bin/mcpkg after building.")
	}
	return nil
}

func lifecycle(dir string) error {
	game := filepath.Join(dir, "game")
	if err := os.MkdirAll(filepath.Join(game, "mods"), 0700); err != nil {
		return err
	}
	marker := filepath.Join(game, "mods", "preserve.jar")
	if err := os.WriteFile(marker, []byte("preserve"), 0600); err != nil {
		return err
	}
	p := &profiles.Profile{Name: "main", MinecraftVersion: "26.3", Loader: "fabric", GameDir: game, Mods: []profiles.InstalledMod{{ProjectID: "modid", Slug: "example", VersionID: "releaseid", Version: "1", Filename: "preserve.jar", Pinned: true}}}
	if err := profiles.Save(p); err != nil {
		return err
	}
	stale, err := profiles.Load("main")
	if err != nil {
		return err
	}
	if err := profiles.Rename("main", "renamed"); err != nil {
		return err
	}
	renamed, err := profiles.Load("renamed")
	if err != nil {
		return err
	}
	if !renamed.Mods[0].Pinned || renamed.GameDir != game {
		return errors.New("rename lost saved configuration")
	}
	if profiles.CheckFresh(stale) == nil {
		return errors.New("stale profile remained writable after rename")
	}
	another := *renamed
	another.Name = "occupied"
	if err := profiles.Save(&another); err != nil {
		return err
	}
	if profiles.Rename("renamed", "occupied") == nil {
		return errors.New("rename overwrote an existing profile")
	}
	if err := profiles.Remove("renamed"); err != nil {
		return err
	}
	if profiles.CheckFresh(renamed) == nil {
		return errors.New("removed profile could be recreated by stale writer")
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "preserve" {
		return errors.New("profile removal altered Minecraft files")
	}
	if err := profiles.Remove("occupied"); err != nil {
		return err
	}
	return nil
}

func refresh(dir string) error {
	instance := filepath.Join(dir, "instance")
	if err := os.MkdirAll(filepath.Join(instance, ".minecraft"), 0700); err != nil {
		return err
	}
	p := &profiles.Profile{Name: "refresh", MinecraftVersion: "26.3", Loader: "fabric", LoaderVersion: "0.19.0", GameDir: filepath.Join(instance, ".minecraft"), InstanceDir: instance}
	if err := profiles.Save(p); err != nil {
		return err
	}
	writePack := func(game string) error {
		return os.WriteFile(filepath.Join(instance, "mmc-pack.json"), []byte(fmt.Sprintf(`{"components":[{"uid":"net.minecraft","version":%q},{"uid":"net.fabricmc.fabric-loader","version":"0.20.1"}]}`, game)), 0600)
	}
	if err := writePack("26.3"); err != nil {
		return err
	}
	got, changed, err := minecraft.RefreshProfile("refresh")
	if err != nil {
		return err
	}
	if !changed || got.LoaderVersion != "0.20.1" {
		return errors.New("loader metadata not refreshed")
	}
	if err := writePack("26.4"); err != nil {
		return err
	}
	if _, _, err := minecraft.RefreshProfile("refresh"); err == nil {
		return errors.New("refresh silently accepted a game-version migration")
	}
	return profiles.Remove("refresh")
}

func releaseSelection() error {
	matches, known := minecraft.Predicate("26.3", []string{"26.3.x"})
	if !matches || !known {
		return errors.New("Fabric wildcard mismatch")
	}
	list := []modrinth.Version{{ID: "beta", VersionType: "beta", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}, DatePublished: "2026-11-28"}, {ID: "stable", VersionType: "release", GameVersions: []string{"26.3"}, Loaders: []string{"fabric"}, DatePublished: "2026-11-27"}}
	got := modrinth.StableVersions(list, "26.3", "fabric")
	if len(got) != 1 || got[0].ID != "stable" {
		return errors.New("stable-first policy changed")
	}
	return nil
}

func searchSchema() error {
	c := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path != "/v2/search" || q.Get("index") != "downloads" || q.Get("limit") != "10" || q.Get("offset") != "20" || q.Get("facets") != `[["project_type:mod"],["versions:26.3"],["categories:fabric"],["categories:optimization"]]` {
			return nil, fmt.Errorf("unexpected request: %s", r.URL)
		}
		if r.Header.Get("User-Agent") != release.UserAgent {
			return nil, errors.New("incorrect release user agent")
		}
		body := `{"hits":[{"slug":"sodium","title":"Sodium","license":"LGPL-3.0-only","downloads":42,"follows":10,"versions":["26.3"]}],"total_hits":21,"offset":20,"limit":10}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	result, err := c.SearchWithOptions(context.Background(), modrinth.SearchOptions{Query: "sodium", Game: "26.3", Loader: "fabric", Category: "optimization", Sort: "downloads", Limit: 10, Offset: 20})
	if err != nil {
		return err
	}
	if len(result.Hits) != 1 || result.Hits[0].License != "LGPL-3.0-only" || result.TotalHits != 21 {
		return errors.New("incorrect search response decoding")
	}
	return nil
}

func changedJar(dir string) error {
	game := filepath.Join(dir, "jarcheck")
	if err := os.MkdirAll(filepath.Join(game, "mods"), 0700); err != nil {
		return err
	}
	path := filepath.Join(game, "mods", "example.jar")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	w, err := z.Create("fabric.mod.json")
	if err != nil {
		f.Close()
		return err
	}
	if _, err = w.Write([]byte(`{"schemaVersion":1,"id":"example","version":"1.0.0"}`)); err != nil {
		f.Close()
		return err
	}
	if err = z.Close(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	hash := sha1.Sum(data)
	p := &profiles.Profile{Name: "jarcheck", MinecraftVersion: "26.3", Loader: "fabric", GameDir: game, Mods: []profiles.InstalledMod{{ProjectID: "example", Slug: "example", VersionID: "v1", Version: "1.0.0", Filename: "example.jar", FabricID: "example", Hashes: map[string]string{"sha1": hex.EncodeToString(hash[:])}}}}
	if err := profiles.Save(p); err != nil {
		return err
	}
	items, err := mods.Inventory(p)
	if err != nil {
		return err
	}
	if len(items) != 1 || items[0].Status != "managed" {
		return errors.New("valid JAR not identified")
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		return err
	}
	if err := mods.Remove(p, "example"); err == nil {
		return errors.New("removal accepted changed JAR")
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "replacement" {
		return errors.New("changed JAR was lost")
	}
	return profiles.Remove("jarcheck")
}

func cliCheck(dir, binary string) error {
	outside := filepath.Join(dir, "outside")
	game := filepath.Join(dir, "cli-game")
	if err := os.MkdirAll(outside, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(game, "mods"), 0700); err != nil {
		return err
	}
	// Execute by PATH rather than by a project-relative source path.
	// A custom binary name also works when supplied explicitly.
	if err := os.Setenv("PATH", filepath.Dir(binary)+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		return err
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command(filepath.Base(binary), args...)
		cmd.Dir = outside
		data, err := cmd.CombinedOutput()
		if err != nil {
			return string(data), fmt.Errorf("%v: %w: %s", args, err, data)
		}
		return string(data), nil
	}
	out, err := run("version")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "mcpkg "+release.Version {
		return fmt.Errorf("unexpected version: %s", out)
	}
	for _, args := range [][]string{
		{"profile", "create", "demo", "--mc", "26.3", "--dir", game, "--no-input"},
		{"profile", "select", "demo"},
		{"profile", "show"},
		{"profile", "rename", "demo", "changed"},
		{"profile", "list"},
		{"mod", "list"},
		{"mod", "upgrade"},
		{"mod", "repair"},
	} {
		if _, err := run(args...); err != nil {
			return err
		}
	}
	out, err = run("relaunch", "--", "sh", "-c", `printf '%s' "$1"`, "launcher", "--launcher-argument")
	if err != nil {
		return err
	}
	if !strings.HasSuffix(out, "--launcher-argument") {
		return fmt.Errorf("relaunch did not forward launcher arguments: %s", out)
	}
	if _, err := run("profile", "remove", "changed"); err != nil {
		return err
	}
	if _, err := os.Stat(game); err != nil {
		return err
	}
	return nil
}
