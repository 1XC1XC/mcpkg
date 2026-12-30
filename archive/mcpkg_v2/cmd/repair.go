package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/mods"
)

func newRepair() *cobra.Command {
	var logPath string
	var applyChanges bool
	command := &cobra.Command{
		Use: "repair", Short: "Plan required dependencies; apply only when requested", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return repair(cmd, logPath, applyChanges)
		},
	}
	command.Flags().StringVar(&logPath, "log", "", "Minecraft log to inspect")
	command.Flags().BoolVar(&applyChanges, "apply", false, "Apply proposed dependency installs")
	return command
}

func repair(cmd *cobra.Command, logPath string, applyChanges bool) error {
	p, err := load()
	if err != nil {
		return err
	}
	if logPath != "" {
		if err := printIssues(cmd, logPath); err != nil {
			return err
		}
	}
	requests := make([]mods.Request, 0, len(p.Mods))
	for _, item := range p.Mods {
		requests = append(requests, mods.Request{Project: item.ProjectID, Version: item.VersionID})
	}
	plan, err := resolve(cmd.Context(), p, requests)
	if err != nil {
		return fmt.Errorf("cannot retain pinned versions: %w; run update or revise pins", err)
	}
	if !mods.HasChanges(p, plan) {
		newDisplay(cmd).success("No missing required Modrinth dependencies detected")
		return nil
	}
	if !applyChanges {
		printPlan(cmd.OutOrStdout(), p, plan)
		newDisplay(cmd).note("Preview only; pass --apply to install")
		return nil
	}
	return apply(cmd, p, plan)
}

func printIssues(cmd *cobra.Command, path string) error {
	issues, err := minecraft.Diagnose(path)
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
