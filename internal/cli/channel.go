package cli

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func prerelease(channel string) bool { return channel == "alpha" || channel == "beta" }

func confirmRelease(cmd *cobra.Command, item mods.Planned) error {
	ok, err := authorizeRelease(cmd, newReader(cmd), item, "Continue? [y/N] ")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("declined %s %s", item.Slug, item.Version.VersionNumber)
	}
	return nil
}

func authorizeRelease(cmd *cobra.Command, reader *bufio.Reader, item mods.Planned, question string) (bool, error) {
	channel := item.Version.VersionType
	label := singleLine(item.Slug + " " + item.Version.VersionNumber + " (" + channel + ")")
	if !isInteractive(cmd) {
		if boolFlag(cmd, "accept-prerelease") {
			return true, nil
		}
		return false, fmt.Errorf("%s requires confirmation. Use --accept-prerelease in automation", label)
	}
	errorDisplay(cmd).caution("Prerelease available: " + label)
	answer, err := prompt(cmd, reader, question)
	if err != nil {
		return false, err
	}
	switch strings.ToLower(answer) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

func confirmPlan(cmd *cobra.Command, p *profiles.Profile, plan []mods.Planned, accepted map[string]bool) error {
	for _, item := range plan {
		if !needsAuthorization(p, item, accepted) {
			continue
		}
		if err := confirmRelease(cmd, item); err != nil {
			return err
		}
		accepted[item.Version.ID] = true
	}
	return nil
}

func needsAuthorization(p *profiles.Profile, item mods.Planned, accepted map[string]bool) bool {
	if accepted[item.Version.ID] || !prerelease(item.Version.VersionType) {
		return false
	}
	if i := p.Index(item.ProjectID); i >= 0 && p.Mods[i].VersionID == item.Version.ID {
		return false
	}
	if i := p.RegistrationIndex(item.ProjectID); i >= 0 && p.Registrations[i].ApprovedRelease == item.Version.ID {
		return false
	}
	return true
}
