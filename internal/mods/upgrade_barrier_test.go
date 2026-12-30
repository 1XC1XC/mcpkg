package mods

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

func TestUpgradeBarriers(t *testing.T) {
	for _, scenario := range []string{"success", "cancel", "save failure"} {
		t.Run(scenario, func(t *testing.T) {
			p := savedTestProfile(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			jar := fakeFabricJar(t, "sodium", "1")
			plan := sodiumPlan(jar, "sodium.jar", "id", "1")
			original, save := downloads, persistProfile
			t.Cleanup(func() { downloads, persistProfile = original, save })
			var events []string
			var verified atomic.Bool
			downloads = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if scenario == "cancel" {
					cancel()
					return nil, req.Context().Err()
				}
				return repairResponse(jar), nil
			})}
			failure := errors.New("save failed")
			persistProfile = func(p *profiles.Profile) error {
				events = append(events, "save")
				if scenario == "save failure" {
					return failure
				}
				return save(p)
			}
			opts := ApplyOptions{
				Resolved: func(changed []Planned, _ []profiles.InstalledMod) error {
					if len(changed) != 1 {
						t.Fatal(changed)
					}
					events = append(events, "resolved")
					return nil
				},
				Downloads: func(entries []Planned) { events = append(events, "download") },
				Transfer: func(name string, n, total int64, ok bool) {
					if ok && n == int64(len(jar)) {
						verified.Store(true)
					}
				},
				Acquired: func(int) {
					if !verified.Load() {
						t.Fatal("unverified")
					}
					events = append(events, "verified")
				},
				Ready:     func() error { events = append(events, "install"); return nil },
				Committed: func() { events = append(events, "committed") },
			}
			err := ApplyWithOptions(ctx, p, plan, opts)
			seq := strings.Join(events, " ")
			if scenario == "success" {
				if err != nil || seq != "resolved download verified install save committed" {
					t.Fatal(seq, err)
				}
				if err = ApplyWithOptions(ctx, p, plan, ApplyOptions{Downloads: func([]Planned) { t.Fatal("re-downloaded") }}); !errors.Is(err, ErrNoChanges) {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(p.ModDir(), "sodium.jar"), []byte("corrupted"), 0600); err != nil {
					t.Fatal(err)
				}
				if isCurrent(p, plan[0]) {
					t.Fatal("corrupt cached jar counted as current")
				}
				return
			}
			if scenario == "cancel" && (!errors.Is(err, context.Canceled) || seq != "resolved download") {
				t.Fatal(seq, err)
			}
			if scenario == "save failure" && (!errors.Is(err, failure) || seq != "resolved download verified install save") {
				t.Fatal(seq, err)
			}
			files, err := os.ReadDir(p.ModDir())
			if err != nil || len(files) != 0 || len(p.Mods) != 0 {
				t.Fatal(files, err, p.Mods)
			}
		})
	}
}

func TestUpgradeRateLimit(t *testing.T) {
	p := savedTestProfile(t)
	for i := 0; i < 12; i++ {
		id := string(rune('a' + i))
		p.Registrations = append(p.Registrations, profiles.Registration{ProjectID: id, Slug: id})
	}
	var calls atomic.Int32
	api := &modrinth.Client{HTTP: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		resp := repairResponse(nil)
		resp.StatusCode = http.StatusTooManyRequests
		return resp, nil
	})}}
	_, err := ResolveUpgrade(context.Background(), api, p, nil)
	var response *modrinth.ResponseError
	if !errors.As(err, &response) || response.StatusCode != 429 || calls.Load() > 4 {
		t.Fatal(err, calls.Load())
	}
}
