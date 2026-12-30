package minecraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mcpkg/internal/profiles"
)

func TestMultiMCPackComponentIdentity(t *testing.T) {
	root := t.TempDir()
	pack := `{"components":[
        {"uid":"net.fabricmc.intermediary","version":"1.16.1"},
        {"uid":"net.fabricmc.fabric-loader","cachedVersion":"0.1.0","version":"0.20.1"},
        {"uid":"net.minecraft","version":"26.3"}
    ]}`
	if err := os.WriteFile(filepath.Join(root, "mmc-pack.json"), []byte(pack), 0600); err != nil {
		t.Fatal(err)
	}
	meta, err := ReadPack(root)
	if err != nil || !meta.Present || meta.MinecraftVersion != "26.3" || meta.IntermediaryVersion != "1.16.1" || meta.Loader != "fabric" || meta.LoaderVersion != "0.20.1" {
		t.Fatalf("metadata: %+v / %v", meta, err)
	}

	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.3", Loader: "fabric", LoaderVersion: "0.20.1", GameDir: filepath.Join(root, ".minecraft"), InstanceDir: root, Launcher: "multimc"}
	if _, err := InspectProfile(p); err != nil {
		t.Fatal(err)
	}
	p.MinecraftVersion = "1.16.1"
	if _, err := InspectProfile(p); err == nil || !strings.Contains(err.Error(), "installed Minecraft 26.3") {
		t.Fatalf("minecraft drift: %v", err)
	}
	p.MinecraftVersion = "26.3"
	p.LoaderVersion = "0.19.0"
	if _, err := InspectProfile(p); err == nil || !strings.Contains(err.Error(), "installed Fabric Loader 0.20.1") {
		t.Fatalf("loader drift: %v", err)
	}
}

func TestMultiMCMetadataUndeterminedAndConflicts(t *testing.T) {
	root := t.TempDir()
	meta, err := ReadPack(root)
	if err != nil || meta.Present {
		t.Fatalf("missing pack: %+v / %v", meta, err)
	}
	p := &profiles.Profile{Name: "test", MinecraftVersion: "1.16.1", Loader: "fabric", GameDir: filepath.Join(root, ".minecraft"), InstanceDir: root, Launcher: "multimc"}
	if _, err := InspectProfile(p); err != nil {
		t.Fatalf("missing should remain undetermined: %v", err)
	}
	file := filepath.Join(root, "mmc-pack.json")
	if err := os.WriteFile(file, []byte(`{"components":[{"uid":"net.minecraftforge","version":"x"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectProfile(p); err == nil || !strings.Contains(err.Error(), "installed loader") {
		t.Fatalf("different loader: %v", err)
	}
	if err := os.WriteFile(file, []byte(`{"components":[{"uid":"net.minecraft","version":"1.16.1"},{"uid":"net.minecraft","version":"1.21"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPack(root); err == nil {
		t.Fatal("conflicting duplicate components must be rejected")
	}
	if err := os.WriteFile(file, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectProfile(p); err == nil {
		t.Fatal("invalid pack must produce actionable error")
	}
}

func TestRequireFabricWhenPackDoesNotIdentifyLoader(t *testing.T) {
	root := t.TempDir()
	pack := `{"components":[{"uid":"net.minecraft","version":"1.21.1"}]}`
	if err := os.WriteFile(filepath.Join(root, "mmc-pack.json"), []byte(pack), 0600); err != nil {
		t.Fatal(err)
	}
	p := &profiles.Profile{Name: "test", MinecraftVersion: "1.21.1", Loader: "fabric", GameDir: filepath.Join(root, ".minecraft"), InstanceDir: root, Launcher: "multimc"}
	if _, err := InspectProfile(p); err != nil {
		t.Fatalf("metadata is simply incomplete: %v", err)
	}
	if _, err := RequireFabric(p); err == nil || !strings.Contains(err.Error(), "not identified") {
		t.Fatalf("mutation should require loader evidence: %v", err)
	}
}
