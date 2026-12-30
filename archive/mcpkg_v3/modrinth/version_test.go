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

func TestCompatibilityEvidence(t *testing.T) {
	v := Version{GameVersions: []string{"1.21.1"}, Loaders: []string{"fabric"}}
	if v.Assess("1.21.1", "fabric") != Compatible {
		t.Fatal("expected compatible")
	}
	if v.Assess("1.20.1", "fabric") != Incompatible {
		t.Fatal("expected game conflict")
	}
	if v.Assess("1.21.1", "forge") != Incompatible {
		t.Fatal("expected loader conflict")
	}
	v.Loaders = nil
	if v.Assess("1.21.1", "fabric") != Undetermined {
		t.Fatal("missing loader evidence is unknown")
	}
}
