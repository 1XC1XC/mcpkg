package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestUpgradeReconcilesRegisteredGraph(t *testing.T) {
	p := savedTestProfile(t)
	rootJar, depJar := fakeFabricJar(t, "sodium", "1"), fakeFabricJar(t, "dep", "1")
	root := sodiumPlan(rootJar, "sodium.jar", "root-v1", "1")[0]
	dep := sodiumPlan(depJar, "dep.jar", "dep-v1", "1")[0]
	dep.ProjectID, dep.Slug, dep.Version.ProjectID = "dep", "dep", "dep"
	dep.File.URL = "https://cdn.modrinth.com/data/dep.jar"
	root.Version.Dependencies = []modrinth.Dependency{{ProjectID: "dep", Type: "required"}}
	root.Version.Files = []modrinth.File{root.File}
	dep.Version.Files = []modrinth.File{dep.File}
	root.Version.VersionType, dep.Version.VersionType = "release", "release"
	responses := map[string]any{
		"/v2/project/sodiumID":    modrinth.Project{ID: "sodiumID", Slug: "sodium", ProjectType: "mod"},
		"/v2/project/dep":         modrinth.Project{ID: "dep", Slug: "dep", ProjectType: "mod"},
		"/v2/project/dep/version": []modrinth.Version{dep.Version},
		"/v2/version/root-v1":     root.Version,
		"/v2/version/dep-v1":      dep.Version,
	}
	api := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		value, ok := responses[req.URL.Path]
		if !ok {
			return nil, errors.New("unexpected API request: " + req.URL.Path)
		}
		body, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		return repairResponse(body), nil
	})}}
	prior := downloads
	t.Cleanup(func() { downloads = prior })
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == dep.File.URL {
			return repairResponse(depJar), nil
		}
		if req.URL.String() == root.File.URL {
			return repairResponse(rootJar), nil
		}
		return nil, errors.New("unexpected download")
	})}
	p.Registrations = []profiles.Registration{{ProjectID: "sodiumID", Slug: "sodium", VersionID: "root-v1"}}
	if err := profiles.Save(p); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	before, err := RepairPlan(ctx, nil, p)
	if err != nil || len(before) != 0 {
		t.Fatalf("pending registration appeared in repair: %v / %v", before, err)
	}
	plan, err := ResolveUpgrade(ctx, api, p, nil)
	if err != nil || len(plan) != 2 || plan[0].Explicit || !plan[1].Explicit {
		t.Fatalf("plan=%+v / %v", plan, err)
	}
	options := ApplyOptions{Reconcile: true}
	if err := ApplyWithOptions(ctx, p, plan, options); err != nil {
		t.Fatal(err)
	}
	if len(p.Mods) != 2 || !p.Mods[0].Automatic || !p.Mods[1].Pinned {
		t.Fatalf("installed state: %+v", p.Mods)
	}
	if err := Unregister(p, "sodium"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.ModDir(), root.File.Filename)); !os.IsNotExist(err) {
		t.Fatalf("root still installed: %v", err)
	}

	unmanaged := filepath.Join(p.ModDir(), "manual.jar")
	if err := os.WriteFile(unmanaged, fakeFabricJar(t, "manual", "1"), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err = ResolveUpgrade(ctx, api, p, nil)
	if err != nil || len(plan) != 0 {
		t.Fatalf("orphan resolved as a root: %v / %v", plan, err)
	}
	fail := errors.New("simulated persistence failure")
	originalSave := persistProfile
	persistProfile = func(*profiles.Profile) error { return fail }
	err = ApplyWithOptions(ctx, p, plan, options)
	persistProfile = originalSave
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	depPath := filepath.Join(p.ModDir(), dep.File.Filename)
	if _, err := os.Stat(depPath); err != nil {
		t.Fatalf("orphan rollback: %v", err)
	}
	if err := ApplyWithOptions(ctx, p, plan, options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(depPath); !os.IsNotExist(err) {
		t.Fatalf("orphan still installed: %v", err)
	}
	if _, err := os.Stat(unmanaged); err != nil {
		t.Fatalf("unmanaged JAR lost: %v", err)
	}
}

func TestUpgradeReleaseChannelsAndDependencyConflict(t *testing.T) {
	responses := map[string]string{
		"/v2/project/root-id":   `{"id":"root-id","slug":"renderer"}`,
		"/v2/project/bridge-id": `{"id":"bridge-id","slug":"fabric-bridge"}`,
		"/v2/project/VSNURh3q":  `{"id":"VSNURh3q","slug":"c2me-fabric"}`,
		"/v2/project/root-id/version": `[
			{"id":"root-release","project_id":"root-id","version_number":"1","version_type":"release","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"root.jar"}],"dependencies":[{"project_id":"bridge-id","dependency_type":"required"}]}]`,
		"/v2/project/bridge-id/version": `[
			{"id":"bridge-stable","project_id":"bridge-id","version_number":"1","version_type":"release","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"bridge.jar"}],"dependencies":[{"project_id":"VSNURh3q","dependency_type":"required"}]},
			{"id":"bridge-beta","project_id":"bridge-id","version_number":"2-beta","version_type":"beta","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"bridge.jar"}]},
			{"id":"bridge-alpha","project_id":"bridge-id","version_number":"3-alpha","version_type":"alpha","date_published":"2026-12-09","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"bridge.jar"}]}]`,
	}
	const alpha = `{"id":"2OBXCS1e","project_id":"VSNURh3q","version_number":"0.4.2-alpha.0.159+26.4","version_type":"alpha","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"c2me.jar"}]}`
	const endpoint = "/v2/project/VSNURh3q/version"
	p := &profiles.Profile{Name: "26v4", MinecraftVersion: "26.4", Loader: "fabric", GameDir: t.TempDir(),
		Registrations: []profiles.Registration{{ProjectID: "root-id", Slug: "renderer"}}}
	api := releaseFixtureClient(t, responses)
	responses[endpoint] = "[" + alpha + "]"
	plan, err := ResolveUpgrade(context.Background(), api, p, nil)
	if err != nil || len(plan) != 3 || plan[0].Version.ID != "2OBXCS1e" || plan[1].Version.ID != "bridge-stable" {
		t.Fatalf("stable leading to matching alpha: %v / %v", plan, err)
	}
	responses[endpoint] = "[" + strings.Replace(alpha, `"26.4"`, `"26.4-rc-2"`, 1) + "]"
	plan, err = ResolveUpgrade(context.Background(), api, p, nil)
	if err != nil || len(plan) != 2 || plan[0].Version.ID != "bridge-beta" {
		t.Fatalf("beta fallback after incompatible dependency: %v / %v", plan, err)
	}
	_, err = ResolveUpgrade(context.Background(), api, p, map[string]map[string]bool{
		"bridge-id": {"bridge-beta": true, "bridge-alpha": true},
	})
	if err == nil || !strings.Contains(err.Error(), "fabric-bridge requires c2me-fabric") || strings.Contains(err.Error(), "VSNURh3q") {
		t.Fatalf("unresolvable transitive dependency: %v", err)
	}
}

func TestExactDependencyConflictsWithPinByReleaseName(t *testing.T) {
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.4", Loader: "fabric", GameDir: t.TempDir(),
		Registrations: []profiles.Registration{{ProjectID: "iris-id", Slug: "iris"}, {ProjectID: "sodium-id", Slug: "sodium", VersionID: "pin-id"}}}
	api := releaseFixtureClient(t, map[string]string{
		"/v2/project/iris-id":         `{"id":"iris-id","slug":"iris"}`,
		"/v2/project/sodium-id":       `{"id":"sodium-id","slug":"sodium"}`,
		"/v2/project/iris-id/version": `[{"id":"iris-r","project_id":"iris-id","version_number":"1","version_type":"release","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"iris.jar"}],"dependencies":[{"version_id":"required-id","dependency_type":"required"}]}]`,
		"/v2/version/pin-id":          `{"id":"pin-id","project_id":"sodium-id","version_number":"0.9.3","version_type":"release","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"sodium.jar"}]}`,
		"/v2/version/required-id":     `{"id":"required-id","project_id":"sodium-id","version_number":"0.9.4-beta","version_type":"beta","game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"sodium.jar"}]}`,
	})
	_, err := ResolveUpgrade(context.Background(), api, p, nil)
	if err == nil || !strings.Contains(err.Error(), "iris requires sodium 0.9.4-beta, but the pin on sodium requires 0.9.3") {
		t.Fatalf("exact dependency conflict: %v", err)
	}
	p.Registrations = p.Registrations[:1]
	plan, err := ResolveUpgrade(context.Background(), api, p, nil)
	if err != nil || len(plan) != 2 || plan[0].Version.ID != "required-id" {
		t.Fatalf("exact beta dependency: %v / %v", plan, err)
	}
}

// Both transfers must enter the transport before either can finish. One corrupt
// response must leave the profile and instance exactly as they were.
func TestConcurrentDownloadFailure(t *testing.T) {
	p := savedTestProfile(t)
	body := fakeFabricJar(t, "sodium", "1")
	good := sodiumPlan(body, "good.jar", "good-v", "1")[0]
	bad := good
	bad.Slug, bad.ProjectID, bad.Version.ProjectID, bad.Version.ID = "bad", "bad", "bad", "bad-v"
	bad.File.Filename = "bad.jar"
	bad.File.URL = "https://cdn.modrinth.com/bad"
	prior := downloads
	t.Cleanup(func() { downloads = prior })
	var arrived atomic.Int32
	both := make(chan struct{})
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-both:
		}
		if req.URL.Path == "/bad" {
			return repairResponse([]byte("corrupt")), nil
		}
		return repairResponse(body), nil
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := ApplyWithOptions(ctx, p, []Planned{good, bad}, ApplyOptions{Acquired: func(int) { t.Error("reported successful acquisition") }, Ready: func() error { t.Error("reached commit"); return nil }})
	if err == nil || !strings.Contains(err.Error(), "bad: SHA-512 checksum mismatch") {
		t.Fatal(err)
	}
	files, err := os.ReadDir(p.ModDir())
	if err != nil || len(files) != 0 || len(p.Mods) != 0 {
		t.Fatalf("files %v, mods %v, error %v", files, p.Mods, err)
	}
}

func BenchmarkDownloadBatch(b *testing.B) {
	// An injected per-request delay isolates the overlap available from eight
	// independent files. Use the actual transfer, checksum and staging path.
	prior := downloads
	b.Cleanup(func() { downloads = prior })
	body := []byte(strings.Repeat("x", 65536))
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		time.Sleep(15 * time.Millisecond)
		return repairResponse(body), nil
	})}
	file := sodiumPlan(body, "artifact.jar", "1", "1")[0].File
	for _, concurrent := range []bool{false, true} {
		name := "serial"
		if concurrent {
			name = "four-workers"
		}
		b.Run(name, func(b *testing.B) {
			dir := b.TempDir()
			work := func(ctx context.Context, i int) error {
				path := filepath.Join(dir, strconv.Itoa(i))
				if err := download(ctx, file, path, func(int64, int64, bool) {}); err != nil {
					return err
				}
				return os.Remove(path)
			}
			for n := 0; n < b.N; n++ {
				ctx := context.Background()
				if concurrent {
					if err := parallel(ctx, 8, work); err != nil {
						b.Fatal(err)
					}
					continue
				}
				for i := 0; i < 8; i++ {
					if err := work(ctx, i); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestCancelledUpgradeJoinsTransfers(t *testing.T) {
	p := savedTestProfile(t)
	entry := sodiumPlan(fakeFabricJar(t, "test", "1"), "test.jar", "test-id", "1")[0]
	prior := downloads
	defer func() { downloads = prior }()
	started := make(chan struct{})
	downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	err := Apply(ctx, p, []Planned{entry})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	files, err := os.ReadDir(p.ModDir())
	if err != nil || len(files) != 0 || len(p.Mods) != 0 {
		t.Fatalf("after cancellation: %v %v %v", files, p.Mods, err)
	}
}

func TestParallelMetadataResolvesInGraphOrder(t *testing.T) {
	p := savedTestProfile(t)
	for _, id := range []string{"zeta", "alpha"} {
		p.Registrations = append(p.Registrations, profiles.Registration{ProjectID: id, Slug: id})
	}
	var requests atomic.Int32
	both := make(chan struct{})
	api := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		parts := strings.Split(req.URL.Path, "/")
		id := parts[3]
		if len(parts) == 4 {
			return repairResponse([]byte(fmt.Sprintf(`{"id":%q,"slug":%q}`, id, id))), nil
		}
		if requests.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		release := fmt.Sprintf(`[{"id":"%s-v","project_id":%q,"version_number":"1","version_type":"release","game_versions":["26.3"],"loaders":["fabric"],"files":[{"filename":"%s.jar"}]}]`, id, id, id)
		return repairResponse([]byte(release)), nil
	})}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	plan, err := ResolveUpgrade(ctx, api, p, nil)
	if err != nil || len(plan) != 2 || plan[0].Slug != "alpha" || plan[1].Slug != "zeta" || requests.Load() != 2 {
		t.Fatalf("plan %v, version queries %d, error %v", plan, requests.Load(), err)
	}
}

func TestDeclinedPrereleaseFallback(t *testing.T) {
	version := func(id, channel, date string) string {
		return fmt.Sprintf(`{"id":%q,"project_id":"preview","version_number":%q,"version_type":%q,"date_published":%q,"game_versions":["26.4"],"loaders":["fabric"],"files":[{"filename":"preview.jar"}]}`, id, id, channel, date)
	}
	installed := version("installed", "alpha", "2026-01-01")
	beta := version("new-beta", "beta", "2026-03-01")
	stable := version("stable", "release", "2026-02-01")
	p := &profiles.Profile{Name: "test", MinecraftVersion: "26.4", Loader: "fabric", GameDir: t.TempDir(), Mods: []profiles.InstalledMod{{ProjectID: "preview", VersionID: "installed"}}, Registrations: []profiles.Registration{{ProjectID: "preview", Slug: "preview"}}}
	for _, test := range []struct{ name, versions, want string }{
		{"retain installed", beta, "installed"},
		{"eligible stable", beta + "," + stable, "stable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := releaseFixtureClient(t, map[string]string{
				"/v2/project/preview":         `{"id":"preview","slug":"preview"}`,
				"/v2/project/preview/version": "[" + test.versions + "]",
				"/v2/version/installed":       installed,
			})
			plan, err := ResolveSelectedUpgrade(context.Background(), api, p, nil, nil, UpgradeSelection{StableOnly: map[string]bool{"preview": true}})
			if err != nil || len(plan) != 1 || plan[0].Version.ID != test.want {
				t.Fatalf("plan=%v error=%v", plan, err)
			}
		})
	}
}
