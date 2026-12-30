package cmd

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
	"mcpkg/mods"
	"mcpkg/profiles"
)

func newLaunch() *cobra.Command {
	var retry, autoRepair bool
	var attempts int
	command := &cobra.Command{
		Use: "launch -- COMMAND [ARG...]", Short: "Run an explicitly supplied Minecraft launcher command",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return launchOptions(cmd, args, retry, autoRepair, attempts)
		},
	}
	command.Flags().BoolVar(&retry, "retry", false, "Retry a failed launcher command once (without changing mods)")
	command.Flags().BoolVar(&autoRepair, "auto-repair", false, "Use recognized Fabric dependency failures to resolve mods and relaunch")
	command.Flags().IntVar(&attempts, "attempts", 3, "Maximum automatic dependency repair attempts (1-8)")
	return command
}

// launch retains its previous signature for existing direct CLI tests.
func launch(cmd *cobra.Command, args []string, retry bool) error {
	return launchOptions(cmd, args, retry, false, 3)
}

func launchOptions(cmd *cobra.Command, args []string, retry, autoRepair bool, attempts int) error {
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if !autoRepair {
		err := minecraft.Launch(cmd.Context(), p.GameDir, args)
		if err == nil || !retry {
			return err
		}
		return minecraft.Launch(cmd.Context(), p.GameDir, args)
	}
	if retry {
		return errors.New("--retry and --auto-repair cannot be combined")
	}
	if attempts < 1 || attempts > 8 {
		return errors.New("--attempts must be between 1 and 8")
	}
	return launchAndRepair(cmd, p, args, attempts)
}

func launchAndRepair(cmd *cobra.Command, p *profiles.Profile, command []string, attempts int) error {
	seen := map[string]bool{}
	for i := 0; i <= attempts; i++ {
		state := configurationKey(p)
		if seen[state] {
			return errors.New("automatic repair repeated an already attempted configuration")
		}
		seen[state] = true
		path, launchErr := minecraft.LaunchWithLog(cmd.Context(), p.GameDir, command, cmd.OutOrStdout())
		if path == "" {
			return launchErr
		}
		issues, logErr := minecraft.Diagnose(path)
		os.Remove(path) // capture is ephemeral, including in --debug mode
		if launchErr == nil {
			return nil
		}
		if logErr != nil {
			return fmt.Errorf("launch failed: %w; diagnostic read: %v", launchErr, logErr)
		}
		if i == attempts {
			return fmt.Errorf("launch failed after %d repair attempts: %w", attempts, launchErr)
		}
		exclusions := mods.ExclusionsFromIssues(p, issues)
		if len(exclusions) == 0 {
			return fmt.Errorf("launch failed without a recognized, actionable Fabric dependency conflict: %w", launchErr)
		}
		newDisplay(cmd).caution(fmt.Sprintf("Fabric dependency conflict detected; resolving alternative releases (attempt %d/%d)", i+1, attempts))
		if err := executeRequests(cmd, p, nil, exclusions); err != nil {
			return fmt.Errorf("automatic dependency repair: %w", err)
		}
		if configurationKey(p) == state {
			return errors.New("dependency repair produced no new installed configuration")
		}
	}
	return errors.New("automatic repair search exhausted")
}

func configurationKey(p *profiles.Profile) string {
	parts := make([]string, len(p.Mods))
	for i, mod := range p.Mods {
		parts[i] = mod.ProjectID + "=" + mod.VersionID
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}
