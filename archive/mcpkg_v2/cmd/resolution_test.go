package cmd

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"mcpkg/profiles"
)

func savedCLIProfile(t *testing.T, name string) {
	t.Helper()
	err := profiles.Save(&profiles.Profile{
		Name: name, MinecraftVersion: "1.21.1", Loader: "fabric",
		GameDir: filepath.Join(t.TempDir(), "game"),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func executeCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := newRoot()
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	err := root.Execute()
	return output.String(), err
}

func TestProfileShowByPositionalName(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	savedCLIProfile(t, "Testing")
	output, err := executeCLI(t, "profile", "show", "Testing")
	if err != nil || !strings.Contains(output, "Testing: 1.21.1 / fabric") {
		t.Fatalf("profile show NAME: %q, %v", output, err)
	}
	output, err = executeCLI(t, "profile", "show")
	if err != nil || !strings.Contains(output, "Testing:") {
		t.Fatalf("profile show with sole fallback: %q, %v", output, err)
	}
	output, err = executeCLI(t, "list")
	if err != nil || output != "" {
		t.Fatalf("list with sole fallback: %q, %v", output, err)
	}
	_, err = executeCLI(t, "rollback", "--list")
	if err != nil {
		t.Fatalf("rollback list with sole fallback: %v", err)
	}
}

func TestExplicitFlagAndPositionalConflict(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	savedCLIProfile(t, "Testing")
	savedCLIProfile(t, "Other")
	output, err := executeCLI(t, "profile", "show", "Testing", "--profile", "Testing")
	if err != nil || !strings.Contains(output, "Testing:") {
		t.Fatalf("identical positional/flag selectors: %q, %v", output, err)
	}
	_, err = executeCLI(t, "profile", "show", "Testing", "--profile", "Other")
	if err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("conflicting selectors: %v", err)
	}
	output, err = executeCLI(t, "--profile", "Other", "list")
	if err != nil || output != "" {
		t.Fatalf("explicit list flag: %q, %v", output, err)
	}
	_, err = executeCLI(t, "update")
	if err == nil || !strings.Contains(err.Error(), "Other, Testing") {
		t.Fatalf("ambiguous update profile: %v", err)
	}
	_, err = executeCLI(t, "profile", "show", "Missing")
	if err == nil || !strings.Contains(err.Error(), "profile list") {
		t.Fatalf("missing positional profile: %v", err)
	}
}

func TestEmptyProfilesShowActionableError(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, err := executeCLI(t, "profile", "show")
	if err == nil || !strings.Contains(err.Error(), "profile create") {
		t.Fatalf("empty profile selection: %v", err)
	}
}

func TestProfileShowHelpAndCompletion(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	savedCLIProfile(t, "Testing")
	out, err := executeCLI(t, "profile", "show", "--help")
	if err != nil || !strings.Contains(out, "show [NAME]") {
		t.Fatalf("show help: %q, %v", out, err)
	}
	command := showProfile()
	values, _ := command.ValidArgsFunction(command, nil, "Te")
	if len(values) != 1 || values[0] != "Testing" {
		t.Fatalf("profile positional completion: %v", values)
	}
}
