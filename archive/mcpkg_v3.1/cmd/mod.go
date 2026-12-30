package cmd

import "github.com/spf13/cobra"

// The public CLI has two namespaces; shared operations remain in their
// respective domain packages rather than being duplicated by command aliases.
func newMod() *cobra.Command {
	command := &cobra.Command{Use: "mod", Short: "Discover, install, and manage Fabric mods"}
	command.AddCommand(newAdd(), newRemove(), newList(), newSearch(), newShowMod(),
		newUpdate(), newInstalledVersion(), newVersions(), newPin(), newUnpin())
	return command
}
