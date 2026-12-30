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

func TestResolveNameRequiresSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := ResolveName(""); !errors.Is(err, ErrNoProfiles) {
		t.Fatal(err)
	}
	saveTestProfile(t, "Testing")
	if _, err := ResolveName(""); !errors.Is(err, ErrNoActive) {
		t.Fatal(err)
	}
	saveTestProfile(t, "default")
	if _, err := ResolveName(""); !errors.Is(err, ErrNoActive) {
		t.Fatal(err)
	}
	if err := Select("Testing"); err != nil {
		t.Fatal(err)
	}
	if name, err := ResolveName(""); err != nil || name != "Testing" {
		t.Fatalf("%q / %v", name, err)
	}
	if err := Select("Missing"); !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "profile list") {
		t.Fatal(err)
	}
	if name, err := ResolveName(""); err != nil || name != "Testing" {
		t.Fatalf("%q / %v", name, err)
	}
}
