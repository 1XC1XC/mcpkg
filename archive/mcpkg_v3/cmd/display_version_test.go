package cmd

import (
	"bufio"
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/profiles"
)

func TestDisplayPathShortensHomeOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	inside := filepath.Join(home, ".local", "share", "multimc", "instances", "26.3- Draftout", ".minecraft")
	if actual := displayPath(inside); actual != "~/.local/share/multimc/instances/26.3- Draftout/.minecraft" {
		t.Fatalf("home directory: %q", actual)
	}
	if actual := displayPath(home); actual != "~" {
		t.Fatalf("home root: %q", actual)
	}
	sibling := home + "-other/game"
	if actual := displayPath(sibling); actual != sibling {
		t.Fatalf("sibling directory should not collapse: %q", actual)
	}
	if actual := displayPath("relative/game"); actual != "relative/game" {
		t.Fatalf("relative directory should not change: %q", actual)
	}
}

func TestProfileSummaryDebugAndVersion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	instance := filepath.Join(home, ".local", "share", "multimc", "instances", "26.3- Draftout")
	game := filepath.Join(instance, ".minecraft")
	if err := profiles.Save(&profiles.Profile{
		Name: "LOLCOW", MinecraftVersion: "26.3", Loader: "fabric",
		GameDir: game, InstanceDir: instance, Launcher: "multimc",
	}); err != nil {
		t.Fatal(err)
	}

	output, err := executeCLI(t, "--color", "always", "profile", "show", "LOLCOW")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"PROFILE / LOLCOW", "mcpkg v" + Version, "Minecraft", "Loader", "Tracked mods", "~/.local/share/multimc/instances/26.3- Draftout/.minecraft"} {
		if !strings.Contains(output, label) {
			t.Fatalf("missing %q in normal profile view: %s", label, output)
		}
	}
	if strings.Contains(output, "Instance directory") || !strings.Contains(output, "MultiMC") || strings.Contains(output, game) {
		t.Fatalf("normal profile view exposed debug fields or absolute path: %q", output)
	}

	output, err = executeCLI(t, "profile", "show", "LOLCOW", "--color", "always", "-d")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Launcher", "MultiMC", "Instance directory", "~/.local/share/multimc/instances/26.3- Draftout", "Absolute game dir"} {
		if !strings.Contains(output, label) {
			t.Fatalf("missing debug field %q: %s", label, output)
		}
	}
	output, err = executeCLI(t, "--color", "never", "profile", "show", "LOLCOW")
	if err != nil || !strings.Contains(output, "Game: "+game) || strings.Contains(output, "Instance:") {
		t.Fatalf("plain output changed unexpectedly: %q (%v)", output, err)
	}
	output, err = executeCLI(t, "--debug", "--color", "never", "profile", "show", "LOLCOW")
	if err != nil || !strings.Contains(output, "Absolute instance dir: "+instance) {
		t.Fatalf("plain debug output missing instance: %q (%v)", output, err)
	}
	stored, err := profiles.Load("LOLCOW")
	if err != nil || stored.GameDir != game || stored.InstanceDir != instance {
		t.Fatalf("display path leaked into persisted profile: %+v / %v", stored, err)
	}
}

func TestConfirmationAndCreationPathRendering(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := filepath.Join(home, ".local", "share", "multimc", "instances", "26.3")
	game := filepath.Join(root, ".minecraft")
	command := &cobra.Command{}
	var output bytes.Buffer
	command.SetOut(&output)
	old := colorMode
	t.Cleanup(func() { colorMode = old })
	colorMode = "never"
	confirmed, err := confirmInstance(command, bufio.NewReader(strings.NewReader("\n")), minecraft.Instance{InstanceDir: root, GameDir: game})
	if err != nil || !confirmed || !strings.Contains(output.String(), "~/.local/share/multimc/instances/26.3/.minecraft") {
		t.Fatalf("path confirmation should shorten home: %q (%v)", output.String(), err)
	}
	output.Reset()
	colorMode = "always"
	if err := create(command, "Alpha", game, "26.3"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "at ~/.local/share/multimc/instances/26.3/.minecraft") {
		t.Fatalf("success path should shorten home: %q", output.String())
	}
	stored, err := profiles.Load("Alpha")
	if err != nil || stored.GameDir != game {
		t.Fatalf("created path must remain absolute: %+v / %v", stored, err)
	}
}

func TestDedicatedVersionCommand(t *testing.T) {
	output, err := executeCLI(t, "version")
	if err != nil || output != "mcpkg "+Version+"\n" {
		t.Fatalf("version command: %q, %v", output, err)
	}
	root := newRoot()
	if root.Version != "" {
		t.Fatal("--version should not be registered")
	}
}
