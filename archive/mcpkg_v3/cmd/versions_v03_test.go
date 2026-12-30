package cmd

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"mcpkg/modrinth"
	"mcpkg/profiles"
)

func TestReleaseSyntax(t *testing.T) {
	project, version, err := splitProjectVersion("sodium@mc26.3-0.9.2-fabric")
	if err != nil || project != "sodium" || version != "mc26.3-0.9.2-fabric" {
		t.Fatalf("release parsing: %q, %q, %v", project, version, err)
	}
	if _, _, err := splitProjectVersion("sodium@"); err == nil {
		t.Fatal("empty version accepted")
	}
}

func TestPinAndUnpinPersistExactRelease(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	profile := &profiles.Profile{Name: "Testing", MinecraftVersion: "26.3", Loader: "fabric", GameDir: filepath.Join(t.TempDir(), "game"),
		Mods: []profiles.InstalledMod{{ProjectID: "sodiumID", Slug: "sodium", VersionID: "bAZQdGpg", Version: "mc26.3-0.9.2-fabric", Filename: "sodium.jar"}}}
	if err := profiles.Save(profile); err != nil {
		t.Fatal(err)
	}
	command := &cobra.Command{}
	command.SetOut(io.Discard)
	if err := setPin(command, "sodium", true); err != nil {
		t.Fatal(err)
	}
	stored, err := profiles.Load("Testing")
	if err != nil || !stored.Mods[0].Pinned || stored.Mods[0].VersionID != "bAZQdGpg" {
		t.Fatalf("pin persistence: %+v / %v", stored, err)
	}
	if err := setPin(command, "sodium", false); err != nil {
		t.Fatal(err)
	}
	stored, err = profiles.Load("Testing")
	if err != nil || stored.Mods[0].Pinned {
		t.Fatalf("unpin persistence: %+v / %v", stored, err)
	}
}

func TestVersionsListsFilteredModrinthReleases(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := profiles.Save(&profiles.Profile{Name: "Testing", MinecraftVersion: "26.3", Loader: "fabric", GameDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	previous := client
	client = &modrinth.Client{HTTP: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		body := "[]"
		switch req.URL.Path {
		case "/v2/project/sodium":
			body = `{"id":"sodiumID","slug":"sodium","project_type":"mod"}`
		case "/v2/project/sodiumID/version":
			body = `[{"id":"bAZQdGpg","project_id":"sodiumID","version_number":"mc26.3-0.9.2-fabric","version_type":"release","date_published":"2026-10-25T00:00:00Z","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"sodium.jar"}]}]`
		default:
			t.Fatalf("unexpected API endpoint: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	defer func() { client = previous }()
	var output bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output)
	if err := versions(cmd, "sodium", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "bAZQdGpg") || !strings.Contains(output.String(), "2026-10-25") {
		t.Fatalf("releases: %s", output.String())
	}
}
