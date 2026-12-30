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
	p, err := load(cmd)
	if err != nil {
		return err
	}
	var exclusions map[string]map[string]bool
	if logPath != "" {
		issues, err := minecraft.Diagnose(logPath)
		if err != nil {
			return err
		}
		showIssues(cmd, issues)
		exclusions = mods.ExclusionsFromIssues(p, issues)
	}
	plan, err := mods.ResolveExcluding(cmd.Context(), client, p, nil, exclusions)
	if err != nil {
		return fmt.Errorf("cannot resolve installed configuration: %w", err)
	}
	if !mods.HasChanges(p, plan) {
		newDisplay(cmd).success("No required managed dependency changes detected")
		return nil
	}
	if !applyChanges {
		printPlan(cmd.OutOrStdout(), p, plan)
		newDisplay(cmd).note("Preview only; pass --apply to install")
		return nil
	}
	return executeRequests(cmd, p, nil, exclusions)
}

func showIssues(cmd *cobra.Command, issues []minecraft.Issue) {
	view := newDisplay(cmd)
	view.heading("Log diagnosis")
	if len(issues) == 0 {
		view.note("No recognized mod issues in log")
	}
	for _, issue := range issues {
		if issue.SourceMod != "" {
			view.caution(fmt.Sprintf("[%s] %s %s %s %s", issue.Type, issue.SourceMod, issue.Relation, issue.TargetMod, issue.Predicate))
		} else {
			view.caution(fmt.Sprintf("[%s] %s", issue.Type, issue.Detail))
		}
		if debugMode && issue.SourceMod != "" {
			view.note(issue.Detail)
		}
	}
}

func printIssues(cmd *cobra.Command, path string) error {
	issues, err := minecraft.Diagnose(path)
	if err != nil {
		return err
	}
	showIssues(cmd, issues)
	return nil
}
