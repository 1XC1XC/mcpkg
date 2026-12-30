package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/mods"
	"mcpkg/profiles"
)

// executeRequests integrates staged Fabric evidence with Modrinth constraint
// search. No release is retried once its concrete metadata contradicts a plan.
func executeRequests(cmd *cobra.Command, p *profiles.Profile, requests []mods.Request, initial map[string]map[string]bool) error {
	return executeRequestsWithOptions(cmd, p, requests, initial, mods.ApplyOptions{})
}

func executeRequestsWithOptions(cmd *cobra.Command, p *profiles.Profile, requests []mods.Request, initial map[string]map[string]bool, options mods.ApplyOptions) error {
	banned := make(map[string]map[string]bool)
	for id, values := range initial {
		banned[id] = make(map[string]bool)
		for version := range values {
			banned[id][version] = true
		}
	}
	for attempt := 0; attempt < 12; attempt++ {
		plan, err := mods.ResolveExcluding(cmd.Context(), client, p, requests, banned)
		if err != nil {
			return err
		}
		err = applyWithOptions(cmd, p, plan, options)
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
		if debugMode {
			newDisplay(cmd).caution(fmt.Sprintf("Excluded incompatible %s release %s: %s", conflict.ProjectID, conflict.VersionID, conflict.Reason))
		}
	}
	return errors.New("repair search exhausted 12 staged compatibility alternatives")
}
