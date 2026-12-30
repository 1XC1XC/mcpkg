package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"sort"

	"github.com/spf13/cobra"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

type upgradeUI struct {
	view     display
	file     *os.File
	stage    *upgradeStage
	deferred bool
	columns  upgradeColumns
}

func newUpgradeUI(cmd *cobra.Command) *upgradeUI {
	u := &upgradeUI{view: newDisplay(cmd)}
	if u.view.rich && isInteractive(cmd) {
		u.file = u.view.out.(*os.File)
	}
	return u
}

func (u *upgradeUI) resolve(cmd *cobra.Command, p *profiles.Profile, banned map[string]map[string]bool, selection mods.UpgradeSelection) ([]mods.Planned, error) {
	restore := interruptibleUpgrade(cmd)
	defer restore()
	rows := make([]upgradeRow, len(p.Registrations))
	for i, r := range p.Registrations {
		rows[i] = upgradeRow{name: r.Slug, status: statusUnqueued}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	u.start("Queue", rows)
	installed := make(map[string]string, len(p.Mods))
	for _, m := range p.Mods {
		installed[m.ProjectID] = m.VersionID
	}
	// Publish all queued roots before any metadata jobs start.
	u.stage.mark(statusQueued)
	u.stage.mark(statusResolving)
	u.stage.listen()
	observe := func(name string, v *modrinth.Version) {
		status := statusResolving
		if v != nil {
			id, present := installed[v.ProjectID]
			status = changeStatus(present)
			if present && id == v.ID {
				status = statusComplete
			}
		}
		u.stage.events <- upgradeRow{name: name, status: status}
	}
	plan, err := mods.ResolveSelectedUpgrade(cmd.Context(), client, p, banned, observe, selection)
	u.stage.join()
	if err != nil {
		u.fail()
	}
	return plan, err
}

func (u *upgradeUI) apply(cmd *cobra.Command, p *profiles.Profile, plan []mods.Planned) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	var stop context.CancelFunc
	var installation []upgradeRow
	opts := mods.ApplyOptions{Reconcile: true}
	opts.Resolved = func(changed []mods.Planned, obsolete []profiles.InstalledMod) error {
		installation = u.resolveRows(p, plan, changed, obsolete)
		u.finish()
		// Leave Ctrl-C at its default during confirmation. From staging onward
		// cancellation must join active workers and undo uncommitted changes.
		var interrupts context.Context
		interrupts, stop = signal.NotifyContext(ctx, os.Interrupt)
		context.AfterFunc(interrupts, cancel)
		return nil
	}
	opts.Downloads = func(needed []mods.Planned) { u.download(needed, installation) }
	opts.Transfer = u.transfer
	opts.Acquired = func(int) { u.finish() }
	opts.Ready = func() error {
		if len(installation) > 0 {
			u.start("Installation", installation)
		}
		return nil
	}
	opts.Committed = u.committed
	err := mods.ApplyWithOptions(ctx, p, plan, opts)
	if stop != nil {
		stop()
	}
	if errors.Is(err, mods.ErrNoChanges) {
		if u.file == nil && !u.deferred {
			u.view.note("Already up to date")
		}
		return nil
	}
	if err != nil {
		u.fail()
	}
	return err
}

func (u *upgradeUI) committed() {
	if u.stage == nil {
		return
	}
	// Files and the manifest form one transaction. Nothing is final until Save.
	u.stage.mark(statusComplete)
	u.finish()
}

func (u *upgradeUI) resolveRows(p *profiles.Profile, plan, changed []mods.Planned, obsolete []profiles.InstalledMod) []upgradeRow {
	updates := make(map[string]bool, len(changed))
	for _, e := range changed {
		updates[e.ProjectID] = true
	}
	var queue, install []upgradeRow
	for _, e := range plan {
		r := upgradeRow{name: e.Slug, status: statusComplete, target: releaseLabel(u.view, e.Version.VersionNumber, e.Version.VersionType)}
		i := p.Index(e.ProjectID)
		if i >= 0 {
			m := p.Mods[i]
			r.current = releaseLabel(u.view, m.Version, m.Channel)
		}
		if updates[e.ProjectID] {
			r.status = changeStatus(i >= 0)
			install = append(install, r)
		}
		queue = append(queue, r)
	}
	for _, m := range obsolete {
		r := upgradeRow{name: m.Slug, status: statusUpgrading, current: releaseLabel(u.view, m.Version, m.Channel), target: "Removed"}
		queue = append(queue, r)
		install = append(install, r)
	}
	u.columns = measureUpgrade(queue)
	u.stage.rows = queue
	return install
}

func changeStatus(installed bool) upgradeStatus {
	if installed {
		return statusUpgrading
	}
	return statusAdding
}

func (u *upgradeUI) download(needed []mods.Planned, installation []upgradeRow) {
	planned := make(map[string]upgradeRow, len(installation))
	for _, row := range installation {
		planned[row.name] = row
	}
	rows := make([]upgradeRow, len(needed))
	for i, e := range needed {
		rows[i] = planned[e.Slug]
		rows[i].total = e.File.Size
	}
	u.start("Download", rows)
	u.stage.listen()
}

func (u *upgradeUI) transfer(name string, n, total int64, verified bool) {
	r := upgradeRow{name: name, received: n, total: total}
	if verified {
		r.status = statusComplete
	}
	u.stage.events <- r
}

func (u *upgradeUI) fail() {
	if u.stage == nil {
		return
	}
	u.stage.join()
	for i, r := range u.stage.rows {
		if u.stage.title == "Queue" || r.status != statusComplete {
			u.stage.rows[i].status = statusFailed
		}
	}
	u.finish()
}

func transition(d display, old profiles.InstalledMod, v modrinth.Version) string {
	return releaseLabel(d, old.Version, old.Channel) + " " + d.paint(colorAccent, "→") + " " + releaseLabel(d, v.VersionNumber, v.VersionType)
}
