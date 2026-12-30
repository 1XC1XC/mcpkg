package profiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileSaveAndLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := &Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := Load("test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != p.Name || got.GameDir != p.GameDir {
		t.Fatalf("unexpected profile: %+v", got)
	}
}

func TestRejectUnsafePaths(t *testing.T) {
	p := &Profile{Name: "valid", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: "/"}
	if err := Validate(p); err == nil {
		t.Fatal("expected unsafe game dir to fail")
	}
	p.GameDir = t.TempDir()
	p.Mods = []InstalledMod{{Filename: "../unsafe.jar"}}
	if err := Validate(p); err == nil {
		t.Fatal("expected unsafe filename to fail")
	}
}

func TestSnapshotRestore(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := &Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(p.ModDir(), "existing.jar")
	if err := os.WriteFile(jar, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	id, err := Snapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jar, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Restore(p.Name, id); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(jar)
	if err != nil || string(data) != "old" {
		t.Fatalf("restore: %q, %v", data, err)
	}
}

func TestRestorePreservesFilesWhenBackupIsIncomplete(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := &Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.ModDir(), 0755); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(p.ModDir(), "mod.jar")
	if err := os.WriteFile(jar, []byte("before"), 0644); err != nil {
		t.Fatal(err)
	}
	id, err := Snapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	root, err := backupDir(p.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, id, ".complete")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jar, []byte("after"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Restore(p.Name, id); err == nil {
		t.Fatal("expected incomplete backup to fail")
	}
	data, err := os.ReadFile(jar)
	if err != nil || string(data) != "after" {
		t.Fatalf("current jar changed after failed restore: %q, %v", data, err)
	}
}

func TestRestoreOnlyAffectsJars(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := &Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.ModDir(), "directory.jar"), 0755); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(p.ModDir(), "existing.JAR")
	if err := os.WriteFile(jar, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	id, err := Snapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jar, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.ModDir(), "later.jar"), []byte("later"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.ModDir(), "notes.txt"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Restore(p.Name, id); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(jar); err != nil || string(data) != "old" {
		t.Fatalf("jar restore: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(p.ModDir(), "later.jar")); !os.IsNotExist(err) {
		t.Fatalf("new jar remains after restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.ModDir(), "notes.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.ModDir(), "directory.jar")); err != nil {
		t.Fatal(err)
	}
}

func TestFabricOnly(t *testing.T) {
	p := &Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: t.TempDir()}
	if err := Validate(p); err != nil {
		t.Fatal(err)
	}
	p.Loader = "quilt"
	if err := Validate(p); err == nil {
		t.Fatal("expected non-Fabric profile rejection")
	}
}
