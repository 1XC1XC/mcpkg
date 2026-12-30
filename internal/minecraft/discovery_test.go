package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func mustWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverMultiMC(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".local", "share", "multimc")
	instances := filepath.Join(root, "instances")
	mustWrite(t, filepath.Join(instances, "1.16.1", "instance.cfg"), "name=One Six\nInstanceType=OneSix\n")
	mustWrite(t, filepath.Join(instances, "26.3- Draftout", "mmc-pack.json"), `{"formatVersion":1,"components":[{"uid":"net.minecraft"}]}`)
	mustWrite(t, filepath.Join(instances, "_LAUNCHER_TEMP", "instance.cfg"), "name=Temp\nInstanceType=OneSix\n")
	mustWrite(t, filepath.Join(instances, "_MMC_TEMP", "instance.cfg"), "name=Temp\nInstanceType=OneSix\n")
	mustWrite(t, filepath.Join(instances, "junk", "random.txt"), "not an instance")
	mustWrite(t, filepath.Join(instances, "Run", "readme.txt"), "unrelated folder")
	mustWrite(t, filepath.Join(instances, "LooksLikeMinecraft", ".minecraft", "options.txt"), "gamma:1")
	mustWrite(t, filepath.Join(instances, "instgroups.json"), "{}")
	mustWrite(t, filepath.Join(instances, "NoCfg", ".minecraft", "options.txt"), "gamma:1")
	if err := os.Symlink(filepath.Join(instances, "1.16.1"), filepath.Join(instances, "symlink")); err != nil {
		t.Fatal(err)
	}
	found := DiscoverAt(DiscoveryOptions{Home: home})
	if len(found) != 1 || found[0].ID != "multimc" {
		t.Fatalf("launchers: %+v", found)
	}
	choices, err := ScanInstances(found[0])
	if err != nil || len(choices) != 2 {
		t.Fatalf("instances: %+v / %v", choices, err)
	}
	if choices[0].Name != "1.16.1" || choices[1].Name != "26.3- Draftout" {
		t.Fatalf("instances: %+v", choices)
	}
	if choices[0].GameDir != filepath.Join(instances, "1.16.1", ".minecraft") {
		t.Fatalf("newly created instance path: %+v", choices[0])
	}
}

func TestRelocatedPrismAndFlatpak(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".var", "app", "org.prismlauncher.PrismLauncher", "data", "PrismLauncher")
	custom := filepath.Join(home, "my-prism-instances")
	mustWrite(t, filepath.Join(root, "prismlauncher.cfg"), "InstanceDir="+custom+"\n")
	mustWrite(t, filepath.Join(custom, "Survival", "instance.cfg"), "[General]\nname=Survival\nInstanceType=OneSix\n")
	if err := os.MkdirAll(filepath.Join(custom, "Survival", "minecraft", "mods"), 0700); err != nil {
		t.Fatal(err)
	}
	found := DiscoverAt(DiscoveryOptions{Home: home})
	if len(found) != 1 || found[0].InstancesDir != custom {
		t.Fatalf("Prism root and custom instance folder: %+v", found)
	}
	choices, err := ScanInstances(found[0])
	if err != nil || len(choices) != 1 || choices[0].GameDir != filepath.Join(custom, "Survival", "minecraft") {
		t.Fatalf("Prism instance: %+v / %v", choices, err)
	}
}

func TestVanillaProfiles(t *testing.T) {
	home := t.TempDir()
	game := filepath.Join(home, ".minecraft")
	custom := filepath.Join(home, "Modded Survival")
	mustWrite(t, filepath.Join(game, "launcher_profiles.json"), `{"profiles":{"one":{"name":"Fabric 1.21","gameDir":"`+custom+`"},"two":{"name":"Default"}}}`)
	found := DiscoverAt(DiscoveryOptions{Home: home})
	if len(found) != 1 || found[0].ID != "minecraft" {
		t.Fatalf("launchers: %+v", found)
	}
	entries, err := ScanInstances(found[0])
	if err != nil || len(entries) != 2 {
		t.Fatalf("vanilla: %+v / %v", entries, err)
	}
}

func TestManualRootAndPath(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "instance")
	mustWrite(t, filepath.Join(root, "instance.cfg"), "name=New\nInstanceType=OneSix\n")
	instance, err := ResolveInstanceRoot(root)
	if err != nil || instance.GameDir != filepath.Join(root, ".minecraft") {
		t.Fatalf("root: %+v / %v", instance, err)
	}
	if _, err := ResolveInstanceRoot(filepath.Join(home, "empty")); err == nil {
		t.Fatal("unrelated empty folder must not appear as an instance")
	}
	t.Setenv("HOME", home)
	path, err := GameDir("~/.minecraft")
	if err != nil || path != filepath.Join(home, ".minecraft") {
		t.Fatalf("expand home: %q, %v", path, err)
	}
}

// A directory named Run is not automatically internal: launcher metadata decides.
func TestRunDirectoryRequiresMinecraftEvidence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Run")
	mustWrite(t, filepath.Join(root, "readme.txt"), "not an instance")
	if _, _, err := ValidateInstanceRoot(root); err == nil {
		t.Fatal("ordinary Run folder should not pass validation")
	}
	mustWrite(t, filepath.Join(root, "instance.cfg"), "name=Run\nInstanceType=OneSix\n")
	game, evidence, err := ValidateInstanceRoot(root)
	if err != nil || !evidence.Metadata || game != filepath.Join(root, ".minecraft") {
		t.Fatalf("metadata-only instance named Run: %q, %+v, %v", game, evidence, err)
	}
}
