package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

type changeOptions struct {
	exclusions     map[string]map[string]bool
	upgrade        bool
	outputToStderr bool
}

// executeRequests retries when staged Fabric metadata rules out a candidate.
func executeRequests(cmd *cobra.Command, p *profiles.Profile, requests []mods.Request, options changeOptions) error {
	view := newDisplay(cmd)
	if options.outputToStderr {
		view = errorDisplay(cmd)
	}
	if !options.upgrade {
		progress(cmd, "Resolving compatible mod releases…")
	}
	banned := make(map[string]map[string]bool)
	mergeExclusions(banned, options.exclusions)
	accepted := map[string]bool{}
	selection := mods.UpgradeSelection{StableOnly: map[string]bool{}, Held: map[string]bool{}}
	reader := newReader(cmd)
	var lastConflict *mods.FabricConflict
	for attempt := 0; attempt < 12; attempt++ {
		var ui *upgradeUI
		var plan []mods.Planned
		var err error
		if options.upgrade {
			ui = newUpgradeUI(cmd)
			plan, err = ui.resolve(cmd, p, banned, selection)
		} else {
			plan, err = mods.ResolveExcluding(cmd.Context(), client, p, requests, banned)
		}
		if err != nil {
			if lastConflict != nil && cmd.Context().Err() == nil {
				return fmt.Errorf("%w. Last Fabric check: %s", err, lastConflict.Reason)
			}
			return fmt.Errorf("resolution failed: %w", err)
		}
		if options.upgrade {
			plan, err = ui.selectReleases(cmd, reader, p, plan, banned, selection, accepted)
			if err != nil {
				return err
			}
			err = ui.apply(cmd, p, plan)
		} else {
			if err := confirmPlan(cmd, p, plan, accepted); err != nil {
				return err
			}
			progress(cmd, "Checking and staging mod files…")
			err = applyWithOptions(cmd, view, p, plan, mods.ApplyOptions{})
		}
		var conflict *mods.FabricConflict
		if !errors.As(err, &conflict) {
			return err
		}
		if conflict.ProjectID == "" || conflict.VersionID == "" {
			return err
		}
		if banned[conflict.ProjectID] == nil {
			banned[conflict.ProjectID] = make(map[string]bool)
		}
		if banned[conflict.ProjectID][conflict.VersionID] {
			return err
		}
		banned[conflict.ProjectID][conflict.VersionID] = true
		lastConflict = conflict
		if boolFlag(cmd, "debug") {
			errorDisplay(cmd).caution(fmt.Sprintf("Excluded incompatible %s release %s: %s", conflict.ProjectID, conflict.VersionID, conflict.Reason))
		}
	}
	return fmt.Errorf("stopped after 12 Fabric compatibility checks: %w", lastConflict)
}

func mergeExclusions(target, additional map[string]map[string]bool) {
	for project, releases := range additional {
		if target[project] == nil {
			target[project] = make(map[string]bool)
		}
		for release := range releases {
			target[project][release] = true
		}
	}
}
