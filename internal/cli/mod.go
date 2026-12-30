package cli

import "github.com/spf13/cobra"

// The public CLI has two namespaces; shared operations remain in their
// respective domain packages rather than being duplicated by command aliases.
func newMod() *cobra.Command {
	command := commandGroup("mod", "Discover and manage mods for the active profile")
	command.AddCommand(newAdd(), newRemove(), newList(), newSearch(), newShowMod(),
		newUpgrade(), newRepair(), newInstalledVersion(), newVersions(), newPin(), newUnpin())
	return command
}
