package cmd

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"mcpkg/profiles"
)

func TestReleaseFlags(t *testing.T) {
	for _, test := range []struct {
		flags   releaseFlags
		allowed []string
	}{
		{releaseFlags{}, []string{"release"}},
		{releaseFlags{beta: true}, []string{"release", "beta"}},
		{releaseFlags{alpha: true}, []string{"release", "alpha"}},
		{releaseFlags{prerelease: true}, []string{"release", "beta", "alpha"}},
		{releaseFlags{all: true}, []string{"release", "beta", "alpha", "unknown"}},
	} {
		for _, kind := range []string{"release", "beta", "alpha", "unknown"} {
			want := false
			for _, allowed := range test.allowed {
				if kind == allowed {
					want = true
				}
			}
			if actual := test.flags.allows(kind); actual != want {
				t.Errorf("%+v / %s: %t", test.flags, kind, actual)
			}
		}
	}
}

func TestCreateProfileReadsMinecraftFromPack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "instance")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mmc-pack.json"), []byte(`{"components":[{"uid":"net.minecraft","version":"26.3"},{"uid":"net.fabricmc.fabric-loader","version":"0.20.1"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	if err := createProfileWithOptions(cmd, nil, profileOptions{name: "test", instanceDir: root, noInput: true}); err != nil {
		t.Fatal(err)
	}
	p, err := profiles.Load("test")
	if err != nil || p.MinecraftVersion != "26.3" || p.LoaderVersion != "0.20.1" {
		t.Fatalf("metadata: %+v, %v", p, err)
	}
	if err := createProfileWithOptions(cmd, nil, profileOptions{name: "wrong", instanceDir: root, gameVersion: "26.31", noInput: true}); err == nil {
		t.Fatal("failed to reject contradictory --mc")
	}
}
