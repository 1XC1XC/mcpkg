package cli

import (
	"bufio"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func (u *upgradeUI) selectReleases(cmd *cobra.Command, reader *bufio.Reader, p *profiles.Profile, plan []mods.Planned, banned map[string]map[string]bool, selection mods.UpgradeSelection, accepted map[string]bool) ([]mods.Planned, error) {
	for {
		var declined string
		for _, item := range plan {
			if !needsAuthorization(p, item, accepted) {
				continue
			}
			// A prompt moves the cursor outside the live frame.
			if u.file != nil {
				u.stage.writeLines(nil)
			}
			included, err := authorizeRelease(cmd, reader, item, "Include this release? [y/N] ")
			if err != nil {
				return nil, err
			}
			if !included {
				declined = item.ProjectID
				break
			}
			accepted[item.Version.ID] = true
		}
		if declined == "" {
			for _, registration := range p.Registrations {
				if selection.Held[registration.ProjectID] && p.Index(registration.ProjectID) < 0 {
					u.view.note("Deferred " + singleLine(registration.Slug))
					u.deferred = true
				}
			}
			return plan, nil
		}
		selection.StableOnly[declined] = true
		resolve := func() ([]mods.Planned, error) {
			restore := interruptibleUpgrade(cmd)
			defer restore()
			return mods.ResolveSelectedUpgrade(cmd.Context(), client, p, banned, nil, selection)
		}
		next, err := resolve()
		if mods.IsReleaseConflict(err) {
			// A required prerelease can also block a pending or pinned parent.
			// Keep affected roots at their installed version, or pending if new.
			holdDependentRoots(plan, declined, selection.Held)
			next, err = resolve()
		}
		if err != nil {
			return nil, err
		}
		plan = next
	}
}

func holdDependentRoots(plan []mods.Planned, project string, held map[string]bool) {
	projects := make(map[string]string, len(plan))
	for _, item := range plan {
		projects[item.Version.ID] = item.ProjectID
	}
	parents := make(map[string][]string)
	for _, item := range plan {
		for _, dep := range item.Version.Dependencies {
			if dep.Type != "required" {
				continue
			}
			id := dep.ProjectID
			if id == "" {
				id = projects[dep.VersionID]
			}
			parents[id] = append(parents[id], item.ProjectID)
		}
	}
	pending := []string{project}
	seen := map[string]bool{}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		held[id] = true
		pending = append(pending, parents[id]...)
	}
}
