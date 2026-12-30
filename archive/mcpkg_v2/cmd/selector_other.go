//go:build !linux

package cmd

import "github.com/spf13/cobra"

func selectTTY(_ *cobra.Command, _ string, _ []string) (int, bool, error) {
	return 0, false, nil
}
