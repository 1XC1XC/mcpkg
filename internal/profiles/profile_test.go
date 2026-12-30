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

// Older ModPilot data omits new optional launcher and loader metadata fields.
func TestLegacyModPilotProfileSchemaLoadsWithoutMutation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "profiles", "Legacy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"name":"Legacy","minecraft_version":"1.16.1","loader":"fabric","game_dir":"/tmp/minecraft","mods":[]}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Load("Legacy")
	if err != nil || p.LoaderVersion != "" || p.InstanceDir != "" {
		t.Fatalf("legacy config: %+v / %v", p, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(original) {
		t.Fatalf("inspection modified source: %q, %v", after, err)
	}
}

func TestLegacyPinsAndInstalledDependenciesMigrate(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := profilePath("legacy")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"schema_version":3,"name":"legacy","minecraft_version":"1.21","loader":"fabric","game_dir":"/tmp/minecraft","mods":[{"project_id":"root","slug":"root","version_id":"v1","filename":"root.jar","pinned":true,"dependencies":[{"project_id":"dep","type":"required"}]},{"project_id":"dep","slug":"dep","version_id":"d1","filename":"dep.jar","automatic":true}]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Load("legacy")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Registrations) != 1 || p.Constraint("root") != "v1" || len(p.Mods) != 2 || len(p.Mods[0].Dependencies) != 1 {
		t.Fatalf("migration lost data: %+v", p)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(data) {
		t.Fatalf("read changed legacy data: %s / %v", after, err)
	}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	migrated, err := Load(p.Name)
	if err != nil {
		t.Fatal(err)
	}
	if migrated.SchemaVersion != schemaVersion || migrated.Constraint("root") != "v1" || !migrated.Mods[1].Automatic {
		t.Fatalf("saved migration lost data: %+v", migrated)
	}
}
