//go:build !linux

package cli

import (
	"bufio"
	"os"

	"github.com/spf13/cobra"
)

func isTerminalFile(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func selectTTY(_ *cobra.Command, _ *bufio.Reader, _ string, _ []string) (int, bool, error) {
	return 0, false, nil
}

func withTerminalKeys(_ *cobra.Command, _ func(*os.File) error) (bool, error) {
	return false, nil
}

func terminalSize(_ *os.File) (int, int) { return 80, 24 }
