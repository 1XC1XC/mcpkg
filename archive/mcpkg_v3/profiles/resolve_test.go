package profiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveTestProfile(t *testing.T, name string) {
	t.Helper()
	err := Save(&Profile{Name: name, MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: filepath.Join(t.TempDir(), "game")})
	if err != nil {
		t.Fatal(err)
	}
}

func TestResolveNameSingleAndDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	saveTestProfile(t, "Testing")
	name, err := ResolveName("")
	if err != nil || name != "Testing" {
		t.Fatalf("only profile: %q, %v", name, err)
	}
	saveTestProfile(t, "default")
	name, err = ResolveName("")
	if err != nil || name != "default" {
		t.Fatalf("default precedence: %q, %v", name, err)
	}
	name, err = ResolveName("Testing")
	if err != nil || name != "Testing" {
		t.Fatalf("explicit profile precedence: %q, %v", name, err)
	}
}

func TestResolveNameAmbiguousAndEmpty(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, err := ResolveName("")
	if err == nil || !strings.Contains(err.Error(), "profile create") {
		t.Fatalf("no profiles guidance: %v", err)
	}
	saveTestProfile(t, "Alpha")
	saveTestProfile(t, "Beta")
	_, err = ResolveName("")
	if err == nil || !strings.Contains(err.Error(), "Alpha, Beta") || !strings.Contains(err.Error(), "--profile NAME") {
		t.Fatalf("ambiguous guidance: %v", err)
	}
	_, err = Load("Missing")
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "profile list") {
		t.Fatalf("missing named profile guidance and original error: %v", err)
	}
}
