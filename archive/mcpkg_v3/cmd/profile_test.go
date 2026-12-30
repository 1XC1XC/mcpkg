package cmd

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"mcpkg/modrinth"
	"mcpkg/profiles"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestPromptProfile(t *testing.T) {
	command := &cobra.Command{}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	command.SetIn(strings.NewReader("survival\n\n\n"))
	var output bytes.Buffer
	command.SetOut(&output)
	name, version, directory, err := promptProfile(command, "", "1.21.1", "")
	if err != nil || name != "survival" || version != "1.21.1" || directory != strings.ReplaceAll(os.Getenv("HOME")+"/.minecraft", "//", "/") {
		t.Fatalf("prompt: %q, %q, %q, %v", name, version, directory, err)
	}
	if !strings.Contains(output.String(), "Profile name:") {
		t.Fatal("missing prompt")
	}
}

func TestVersionMenu(t *testing.T) {
	previous := client
	client = &modrinth.Client{HTTP: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"version":"1.21.1","version_type":"release"},{"version":"24w34a","version_type":"snapshot"}]`))}, nil
	})}}
	t.Cleanup(func() { client = previous })
	var output bytes.Buffer
	version, err := promptVersion(&output, bufio.NewReader(strings.NewReader("1\n")), context.Background())
	if err != nil || version != "1.21.1" {
		t.Fatalf("selection: %q, %v", version, err)
	}
	if !strings.Contains(output.String(), "1) 1.21.1") {
		t.Fatalf("missing version choices: %s", output.String())
	}
}

func TestNoninteractiveCreate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("CI", "true")
	command := &cobra.Command{}
	command.SetOut(io.Discard)
	if err := createProfileRun(command, []string{"test"}, "", t.TempDir(), "1.21.1", true); err != nil {
		t.Fatal(err)
	}
	profile, err := profiles.Load("test")
	if err != nil || profile.Loader != "fabric" {
		t.Fatalf("profile: %#v, %v", profile, err)
	}
	if err := createProfileRun(command, nil, "", "", "", true); err == nil {
		t.Fatal("missing profile name and version should fail without prompting")
	}
}

func TestCompletionPrefix(t *testing.T) {
	matches := prefixed([]string{"Survival", "Testing", "server"}, "s")
	if len(matches) != 2 || matches[0] != "Survival" || matches[1] != "server" {
		t.Fatalf("completions: %v", matches)
	}
}

func TestExplicitInstanceDirectory(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Instances", "1.16.1")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "instance.cfg"), []byte("name=Test\nInstanceType=OneSix\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	command := &cobra.Command{}
	command.SetOut(io.Discard)
	err := createProfileWithOptions(command, nil, profileOptions{
		name: "fabric", gameVersion: "1.16.1", instanceDir: root, noInput: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := profiles.Load("fabric")
	if err != nil || profile.InstanceDir != root || profile.GameDir != filepath.Join(root, ".minecraft") {
		t.Fatalf("profile: %+v / %v", profile, err)
	}
}

func TestFlagModeDoesNotRequireDiscovery(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	command := &cobra.Command{}
	command.SetOut(io.Discard)
	directory := filepath.Join(t.TempDir(), "uninitialized")
	if err := createProfileWithOptions(command, nil, profileOptions{
		name: "automation", gameVersion: "1.21.1", gameDir: directory, noInput: true,
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := profiles.Load("automation")
	if err != nil || profile.GameDir != directory || profile.InstanceDir != "" {
		t.Fatalf("profile: %+v / %v", profile, err)
	}
	if _, err := explicitInstance(profileOptions{gameDir: directory, instanceDir: directory}); err == nil {
		t.Fatal("conflicting locators should be rejected")
	}
}

func TestPromptSelectsDiscoveredInstance(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".local", "share", "multimc", "instances", "26.3- Draftout")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "instance.cfg"), []byte("name=Draftout\nInstanceType=OneSix\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	command := &cobra.Command{}
	command.SetIn(strings.NewReader("1\n1\n\n"))
	var output bytes.Buffer
	command.SetOut(&output)
	result, err := promptInstance(command, bufio.NewReader(command.InOrStdin()))
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "26.3- Draftout" || result.InstanceDir != root || result.GameDir != filepath.Join(root, ".minecraft") {
		t.Fatalf("selection: %+v", result)
	}
	if !strings.Contains(output.String(), "Minecraft Directory:") || !strings.Contains(output.String(), "Confirm selection?") {
		t.Fatalf("missing path confirmation: %s", output.String())
	}
}

func TestPromptLauncherChangeRefreshesInstances(t *testing.T) {
	home := t.TempDir()
	multimc := filepath.Join(home, ".local", "share", "multimc", "instances", "Alpha")
	prism := filepath.Join(home, ".local", "share", "PrismLauncher", "instances", "Beta")
	for _, root := range []string{multimc, prism} {
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "instance.cfg"), []byte("name=Test\nInstanceType=OneSix\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	command := &cobra.Command{}
	// MultiMC -> Back -> Prism -> its Beta instance -> Confirm.
	command.SetIn(strings.NewReader("1\n3\n2\n1\n\n"))
	command.SetOut(io.Discard)
	result, err := promptInstance(command, bufio.NewReader(command.InOrStdin()))
	if err != nil || result.Name != "Beta" || result.LauncherID != "prism" {
		t.Fatalf("launcher selection: %+v / %v", result, err)
	}
}
