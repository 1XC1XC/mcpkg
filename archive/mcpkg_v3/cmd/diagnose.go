package cmd

import (
	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/mods"
)

func newDiagnose() *cobra.Command {
	var logPath string
	command := &cobra.Command{
		Use: "diagnose", Short: "Inspect tracked JAR integrity, local Fabric constraints and optional launch logs",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return diagnose(cmd, logPath) },
	}
	command.Flags().StringVar(&logPath, "log", "", "Specific Minecraft log to inspect (not inferred from an earlier launch)")
	return command
}

func diagnose(cmd *cobra.Command, logPath string) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	view := newDisplay(cmd)
	view.heading("Diagnosis / " + p.Name)
	if _, err := minecraft.InspectProfile(p); err != nil {
		view.caution(err.Error())
	}
	findings, err := mods.Audit(p)
	if err != nil {
		return err
	}
	for _, finding := range findings {
		view.caution("[" + finding.Kind + "] " + finding.Project + ": " + finding.Detail)
	}
	if len(findings) == 0 {
		view.success("No local managed-JAR issues detected")
	}
	if logPath != "" {
		return printIssues(cmd, logPath)
	}
	return nil
}
