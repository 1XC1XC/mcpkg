package main

import (
	"fmt"
	"os"

	"mcpkg/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "mcpkg:", err)
		os.Exit(1)
	}
}
