package modrinth

import "testing"

func TestCompatibility(t *testing.T) {
	version := Version{GameVersions: []string{"1.21.1"}, Loaders: []string{"fabric"}}
	if !version.Compatible("1.21.1", "fabric") {
		t.Fatal("expected compatible")
	}
	if version.Compatible("1.20.1", "fabric") {
		t.Fatal("expected incompatible Minecraft version")
	}
}
