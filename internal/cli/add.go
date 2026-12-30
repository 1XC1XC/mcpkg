package cli

import (
	"github.com/spf13/cobra"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func newAdd() *cobra.Command {
	var version string
	var selectVersion bool
	var adoptExisting bool
	command := &cobra.Command{
		Use: "add PROJECT[@VERSION]", Short: "Add a mod to the profile for the next upgrade", Args: cobra.ExactArgs(1),
		Example: "  mcpkg mod add sodium\n  mcpkg mod add sodium --select\n  mcpkg mod upgrade",
		RunE: func(cmd *cobra.Command, args []string) error {
			return registerMod(cmd, args[0], version, selectVersion, adoptExisting)
		},
	}
	command.Flags().StringVar(&version, "version", "", "Select an exact Modrinth release ID or version number")
	command.Flags().BoolVar(&selectVersion, "select", false, "Interactively choose a compatible release")
	command.Flags().BoolVar(&adoptExisting, "adopt", false, "Allow upgrade to adopt a matching unmanaged JAR after verifying its checksum")
	command.RegisterFlagCompletionFunc("version", completeModVersions)
	command.ValidArgsFunction = completeProjects
	return command
}

func registerMod(cmd *cobra.Command, input, requested string, chooseVersion, adoptExisting bool) error {
	project, inline, err := splitProjectVersion(input)
	if err != nil {
		return usageError(cmd, "%s", err)
	}
	if inline != "" && requested != "" && inline != requested {
		return usageError(cmd, "conflicting version selections in PROJECT@VERSION and --version")
	}
	if inline != "" {
		requested = inline
	}
	if chooseVersion && requested != "" {
		return usageError(cmd, "--select conflicts with an explicit version")
	}
	if chooseVersion && !isInteractive(cmd) {
		return usageError(cmd, "interactive selection requires a terminal; use NAME@VERSION")
	}
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if chooseVersion {
		requested, err = versionSelection(cmd, p, project)
		if err != nil {
			return err
		}
	}
	registration, err := lookupRegistration(cmd, p, project, requested)
	if err != nil {
		return err
	}
	registration.Adopt = adoptExisting
	unlock, err := profiles.Lock(p.Name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := profiles.CheckFresh(p); err != nil {
		return err
	}
	index := p.RegistrationIndex(registration.ProjectID)
	if index >= 0 {
		current := p.Registrations[index]
		if registration.VersionID == "" {
			registration.VersionID = current.VersionID
		}
		registration.Adopt = registration.Adopt || current.Adopt
		if registration == current {
			view := newDisplay(cmd)
			view.note(registration.Slug + " is already in " + p.Name + ".")
			view.endSection()
			return nil
		}
		p.Registrations[index] = registration
	} else {
		p.Registrations = append(p.Registrations, registration)
	}
	if err := profiles.Save(p); err != nil {
		return err
	}
	view := newDisplay(cmd)
	switch {
	case p.Index(registration.ProjectID) < 0:
		view.message(colorAccent, "📦", "Added "+registration.Slug)
	case index >= 0:
		view.success("Updated " + registration.Slug + " in " + p.Name + ".")
	default:
		view.message(colorAccent, "📦", "Added "+registration.Slug)
	}
	view.endSection()
	return nil
}

func lookupRegistration(cmd *cobra.Command, p *profiles.Profile, project, requested string) (profiles.Registration, error) {
	if index := p.RegistrationIndex(project); index >= 0 && requested == "" {
		return p.Registrations[index], nil
	}
	selected, err := mods.Select(cmd.Context(), client, p, mods.Request{Project: project, Version: requested})
	if err != nil {
		return profiles.Registration{}, err
	}
	entry := profiles.Registration{ProjectID: selected.ProjectID, Slug: selected.Slug}
	if requested != "" {
		entry.VersionID = selected.Version.ID
		entry.PinLabel = selected.Version.VersionNumber
		entry.PinChannel = selected.Version.VersionType
	}
	if prerelease(selected.Version.VersionType) {
		if err := confirmRelease(cmd, selected); err != nil {
			return entry, err
		}
		entry.ApprovedRelease = selected.Version.ID
	}
	return entry, nil
}
