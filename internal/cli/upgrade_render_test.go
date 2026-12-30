package cli

import (
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
	"strings"
	"testing"
)

func TestUpgradeColumns(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	d := display{color: true}
	r := upgradeRow{name: "測試é", status: statusUpgrading, current: releaseLabel(d, "0.4.2-alpha.0.159", "alpha"), target: releaseLabel(d, "0.4.2-beta.0.160", "beta"), received: 63, total: 100}
	layout := measureUpgrade([]upgradeRow{r, {name: "asyncparticles"}})
	column := -1
	for _, stage := range []string{"Queue", "Download", "Installation"} {
		for _, w := range []int{1, 15, 32, 55, 80, 120} {
			line := layout.fit(w).line(d, stage, r, w)
			if cells(line) >= w {
				t.Fatalf("%d: %q", w, line)
			}
			if w < 80 {
				continue
			}
			if !strings.HasPrefix(line, "    "+colorAccent+"⬆") || !strings.Contains(line, colorWarning) {
				t.Fatal(line)
			}
			label := r.target
			prefix, _, ok := strings.Cut(line, label)
			if !ok {
				t.Fatal(line)
			}
			if column < 0 {
				column = cells(prefix)
			}
			if cells(prefix) != column {
				t.Fatalf("expected column %d: %q", column, line)
			}
			if stage == "Download" && !strings.Contains(line, "63%") {
				t.Fatal(line)
			}
			if stage == "Installation" && !strings.Contains(line, colorAccent+"→") {
				t.Fatal(line)
			}
		}
	}
}

func TestUpgradeFiltering(t *testing.T) {
	p := &profiles.Profile{Mods: []profiles.InstalledMod{{ProjectID: "first", Version: "1"}, {ProjectID: "second", Version: "2"}}}
	plan := []mods.Planned{{ProjectID: "first", Slug: "zeta"}, {ProjectID: "second", Slug: "alpha"}, {ProjectID: "third", Slug: "dep"}}
	u := &upgradeUI{stage: &upgradeStage{}}
	changes := u.resolveRows(p, plan, plan[1:], nil)
	if len(changes) != 2 || changes[0].name != "alpha" || changes[1].name != "dep" || u.stage.rows[0].status != statusComplete {
		t.Fatal(changes, u.stage.rows)
	}
	if changes[0].status != statusUpgrading || changes[1].status != statusAdding {
		t.Fatal(changes)
	}
	u.download(plan[1:], changes)
	u.transfer("dep", 5, 9, false)
	u.stage.join()
	if u.stage.rows[1].status != statusAdding || u.stage.rows[1].received != 5 {
		t.Fatal(u.stage.rows)
	}
	u.stage.listen()
	u.transfer("dep", 9, 9, true)
	u.transfer("alpha", 2, 4, false)
	u.stage.join()
	rows := u.stage.rows
	if rows[0].name != "alpha" || rows[0].received != 2 || rows[0].status != statusUpgrading || rows[1].status != statusComplete {
		t.Fatal(rows)
	}
}

func TestAdditionAndUpgradeTransitions(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	rows := []upgradeRow{
		{name: "new", status: statusAdding, target: "0.9.10"},
		{name: "old", status: statusUpgrading, current: "0.9.9", target: "0.9.10"},
	}
	layout := measureUpgrade(rows).fit(80)
	d := display{color: true}
	for _, title := range []string{"Queue", "Download", "Installation"} {
		line := layout.line(d, title, rows[0], 80)
		if !strings.HasPrefix(line, "    "+colorAccent+"✚") {
			t.Fatal(line)
		}
	}
	added := layout.line(display{}, "Installation", rows[0], 80)
	upgraded := layout.line(display{}, "Installation", rows[1], 80)
	if strings.Index(added, "→") != strings.Index(upgraded, "→") || !strings.HasSuffix(added, "→  0.9.10") {
		t.Fatal(added, upgraded)
	}
	var out strings.Builder
	u := &upgradeUI{view: display{out: &out}}
	u.start("Installation", rows)
	u.committed()
	if got := out.String(); got != "Installation\n✓ new  → 0.9.10\n✓ old  0.9.9 → 0.9.10\n" {
		t.Fatal(got)
	}
}
