package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mcpkg/internal/modrinth"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestManagedModWorkflow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	game := t.TempDir()
	modDir := filepath.Join(game, "mods")
	if err := os.Mkdir(modDir, 0755); err != nil {
		t.Fatal(err)
	}
	var jar bytes.Buffer
	archive := zip.NewWriter(&jar)
	metadata, err := archive.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(metadata, `{"id":"fixture","version":"1"}`); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(modDir, "fixture.jar")
	if err := os.WriteFile(target, jar.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	release := fmt.Sprintf(`{"id":"release-id","project_id":"fixture-id","version_number":"mc1.21-1.2.3-fabric","version_type":"alpha","date_published":"2026-01-01","game_versions":["1.21"],"loaders":["fabric"],"changelog":"Fixture release notes","files":[{"filename":"fixture.jar","hashes":{"sha512":"%x"}}]}`, sha512.Sum512(jar.Bytes()))
	project := `{"project_type":"mod","id":"fixture-id","slug":"fixture","title":"Fixture"}`
	responses := map[string]string{
		"/v2/search":                     `{"hits":[{"slug":"fixture","title":"Fixture"}],"total_hits":1}`,
		"/v2/project/fixture":            project,
		"/v2/project/fixture-id":         project,
		"/v2/project/fixture-id/members": `[]`,
		"/v2/project/fixture-id/version": "[" + release + "]",
		"/v2/version/release-id":         release,
	}
	previous := client
	t.Cleanup(func() { client = previous })
	client = &modrinth.Client{HTTP: &http.Client{Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
		body, ok := responses[req.URL.Path]
		if !ok {
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	if _, _, err := runCommand("mod", "list"); err == nil || !strings.Contains(err.Error(), "profile create") {
		t.Fatal(err)
	}
	runExpect(t, "Created", "profile", "create", "default", "--mc", "1.21", "--dir", game)
	runExpect(t, "Created", "profile", "create", "other", "--mc", "1.21", "--dir", t.TempDir())
	runExpect(t, "Active profile: default", "profile", "select", "default")
	runExpect(t, "Fixture", "mod", "search", "fixture", "--compatible", "--details")
	runExpect(t, "Fixture", "mod", "show", "fixture", "--body")
	runExpect(t, "Fixture release notes", "mod", "show", "fixture@release-id", "--changelog")
	runExpect(t, "2026-01-01", "mod", "versions", "fixture", "--beta", "--alpha", "--prerelease", "--all", "--all-games")
	unrelated := filepath.Join(modDir, "unrelated.txt")
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCommand("mod", "add", "fixture"); err == nil || !strings.Contains(err.Error(), "fixture mc1.21-1.2.3-fabric (alpha)") {
		t.Fatalf("expected prerelease confirmation, got %v", err)
	}
	runExpect(t, "Added", "mod", "add", "fixture", "--accept-prerelease", "--adopt")
	runExpect(t, "pending install", "mod", "list")
	runExpect(t, "already in default", "mod", "add", "fixture")
	runExpect(t, "◌ fixture", "mod", "list", "--color", "always")
	runExpect(t, "already match", "mod", "repair")
	runExpect(t, "Active profile: other", "profile", "select", "other")
	runExpect(t, "No mods.", "mod", "list")
	runExpect(t, "Active profile: default", "profile", "select", "default")
	runExpect(t, "(alpha)", "mod", "upgrade")
	runExpect(t, "fixture  mc1.21-1.2.3-fabric  managed", "mod", "list")
	rich := runExpect(t, "1.2.3 (alpha)", "mod", "list", "--color", "always")
	if strings.Contains(rich, "mc1.21") {
		t.Fatal(rich)
	}
	runExpect(t, "Already up to date", "mod", "upgrade")
	runExpect(t, "Pinned", "mod", "pin", "fixture")
	runExpect(t, "release-id", "mod", "version", "fixture", "-d")
	runExpect(t, "Unpinned", "mod", "unpin", "fixture")
	runExpect(t, "already match", "mod", "repair")
	runExpect(t, "Removed fixture", "mod", "remove", "fixture")
	for _, alias := range []string{"del", "delete", "rm"} {
		runExpect(t, "Added", "mod", "add", "fixture", "--accept-prerelease")
		runExpect(t, "Removed fixture", "mod", alias, "fixture")
		output := runExpect(t, "mcpkg mod remove PROJECT", "mod", alias, "--help")
		if strings.Contains(output, "Aliases:") || strings.Contains(output, "del,") {
			t.Fatal(output)
		}
	}
	if contents, err := os.ReadFile(unrelated); err != nil || string(contents) != "keep" {
		t.Fatalf("unmanaged file: %q / %v", contents, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("managed JAR still present: %v", err)
	}
}

func runExpect(t *testing.T, want string, args ...string) string {
	t.Helper()
	out, _, err := runCommand(args...)
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("%v: stdout=%q error=%v, want %q", args, out, err, want)
	}
	return out
}

func TestLaunchStreamsAndRetries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires Unix")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	game := t.TempDir()
	if err := os.Mkdir(filepath.Join(game, "mods"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCommand("profile", "create", "default", "-m", "1.21", "--dir", game); err != nil {
		t.Fatal(err)
	}
	runExpect(t, "Active profile: default", "profile", "select", "default")
	out, stderr, err := runCommand("launch", "--retry", "--", "/bin/sh", "-c",
		`if [ ! -f tried ]; then touch tried; printf retry >&2; exit 2; fi; printf '%s' "$1"`, "launcher", "--argument")
	if err != nil || out != "--argument" || stderr != "retry" {
		t.Fatalf("stdout=%q stderr=%q error=%v", out, stderr, err)
	}
	out, stderr, err = runCommand("relaunch", "--auto-repair", "--", "/bin/sh", "-c",
		`printf normal; printf diagnostic >&2; exit 7`)
	if err == nil || !strings.Contains(err.Error(), "actionable Fabric") || out != "normal" || !strings.HasSuffix(stderr, "diagnostic") {
		t.Fatalf("stdout=%q stderr=%q error=%v", out, stderr, err)
	}
	if err := os.Mkdir(filepath.Join(game, "mods", ".mcpkg-stage-interrupted"), 0755); err != nil {
		t.Fatal(err)
	}
	out, _, err = runCommand("relaunch", "--", "/bin/sh", "-c", "touch launcher-ran")
	if err == nil || !strings.Contains(err.Error(), "incomplete prior operation") || out != "" {
		t.Fatalf("stdout=%q error=%v", out, err)
	}
	if _, err := os.Stat(filepath.Join(game, "launcher-ran")); !os.IsNotExist(err) {
		t.Fatalf("launcher ran after failed repair: %v", err)
	}
}

func TestProfileLauncherLocatorsAndRefresh(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	instance := filepath.Join(root, "instances", "Survival")
	if err := os.MkdirAll(filepath.Join(instance, ".minecraft", "mods"), 0755); err != nil {
		t.Fatal(err)
	}
	pack := filepath.Join(instance, "mmc-pack.json")
	writePack := func(loader string) {
		t.Helper()
		metadata := fmt.Sprintf(`{"components":[{"uid":"net.minecraft","version":"1.21"},{"uid":"net.fabricmc.fabric-loader","version":%q}]}`, loader)
		if err := os.WriteFile(pack, []byte(metadata), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writePack("0.16.0")
	for _, args := range [][]string{
		{"profile", "create", "prism", "--launcher", "prism", "--launcher-root", root, "--instance", "Survival", "--no-input"},
	} {
		if out, _, err := runCommand(args...); err != nil || !strings.Contains(out, "1.21") {
			t.Fatalf("%v: stdout=%q error=%v", args, out, err)
		}
	}
	if _, _, err := runCommand("profile", "create", "direct", "--instance-dir", instance); err == nil || !strings.Contains(err.Error(), "shares its Minecraft directory") {
		t.Fatal(err)
	}
	writePack("0.16.1")
	out, _, err := runCommand("profile", "refresh", "prism")
	if err != nil || !strings.Contains(out, "Refreshed prism (Fabric 0.16.1)") {
		t.Fatalf("stdout=%q error=%v", out, err)
	}
	out, _, err = runCommand("profile", "create", "conflict", "--instance-dir", instance, "--mc", "1.20", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "contradicts installed Minecraft") || out != "" {
		t.Fatalf("stdout=%q error=%v", out, err)
	}
}
