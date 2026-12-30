package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
)

func newDiagnose() *cobra.Command {
	var logPath string
	command := &cobra.Command{
		Use: "diagnose", Short: "Inspect Fabric/loader log messages", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return diagnose(cmd, logPath)
		},
	}
	command.Flags().StringVar(&logPath, "log", "", "Minecraft/latest.log or crash log")
	return command
}

func diagnose(cmd *cobra.Command, logPath string) error {
	if logPath == "" {
		return errors.New("--log is required")
	}
	issues, err := minecraft.Diagnose(logPath)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Log diagnosis")
	if len(issues) == 0 {
		view.success("No recognized mod issues in log")
	}
	for _, issue := range issues {
		view.caution(fmt.Sprintf("[%s] %s", issue.Type, issue.Detail))
	}
	return nil
}
