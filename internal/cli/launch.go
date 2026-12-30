package cli

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/internal/minecraft"
	"mcpkg/internal/mods"
	"mcpkg/internal/profiles"
)

func newLaunch() *cobra.Command {
	return newLauncherCommand(false)
}

func newRelaunch() *cobra.Command {
	return newLauncherCommand(true)
}

func newLauncherCommand(repairFirst bool) *cobra.Command {
	var retry, autoRepair bool
	var attempts int
	command := &cobra.Command{
		Use: "launch -- COMMAND [ARG...]", Short: "Run an explicitly supplied Minecraft launcher command",
		Example: "  mcpkg launch -- prism-launcher -l MyInstance",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("supply a launcher command after --")
			}
			if cmd.ArgsLenAtDash() > 0 {
				return errors.New("put the launcher command and all its arguments after --")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("attempts") && !autoRepair {
				return usageError(cmd, "--attempts requires --auto-repair")
			}
			return runLauncher(cmd, args, retry, autoRepair, attempts, repairFirst)
		},
	}
	if repairFirst {
		command.Use = "relaunch -- COMMAND [ARG...]"
		command.Example = "  mcpkg relaunch --auto-repair -- prism-launcher -l MyInstance"
		command.Short = "Repair managed mod files and start the supplied Minecraft launcher command"
	}
	command.Flags().BoolVar(&retry, "retry", false, "Retry a failed launcher command once (without changing mods)")
	command.Flags().BoolVar(&autoRepair, "auto-repair", false, "Use recognized Fabric dependency failures to resolve mods and relaunch")
	command.Flags().IntVar(&attempts, "attempts", 3, "Maximum automatic dependency repair attempts (1-8)")
	return command
}

func runLauncher(cmd *cobra.Command, args []string, retry, autoRepair bool, attempts int, repairFirst bool) error {
	if autoRepair && retry {
		return usageError(cmd, "--retry and --auto-repair cannot be combined")
	}
	if autoRepair && (attempts < 1 || attempts > 8) {
		return usageError(cmd, "--attempts must be between 1 and 8")
	}
	p, err := load(cmd)
	if err != nil {
		return err
	}
	if repairFirst {
		if err := repair(cmd, errorDisplay(cmd), p); err != nil {
			return fmt.Errorf("repair before relaunch: %w", err)
		}
	}
	launcher := minecraft.LauncherCommand{
		Directory: p.GameDir, Args: args,
		Input: cmd.InOrStdin(), Output: cmd.OutOrStdout(), Errors: cmd.ErrOrStderr(),
	}
	if autoRepair {
		return launchAndRepair(cmd, p, launcher, attempts)
	}
	err = launcher.Run(cmd.Context())
	if err == nil || !retry || cmd.Context().Err() != nil {
		return err
	}
	progress(cmd, "Launcher failed. Retrying once…")
	return launcher.Run(cmd.Context())
}

func launchAndRepair(cmd *cobra.Command, p *profiles.Profile, launcher minecraft.LauncherCommand, attempts int) error {
	seen := map[string]bool{}
	excluded := make(map[string]map[string]bool)
	for i := 0; i <= attempts; i++ {
		state := configurationKey(p)
		if seen[state] {
			return errors.New("automatic repair repeated an already attempted configuration")
		}
		seen[state] = true
		path, launchErr := launcher.RunWithLog(cmd.Context())
		if path == "" {
			return launchErr
		}
		if launchErr == nil {
			return os.Remove(path)
		}
		issues, logErr := minecraft.Diagnose(path)
		os.Remove(path)
		if err := cmd.Context().Err(); err != nil {
			return err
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
		mergeExclusions(excluded, exclusions)
		errorDisplay(cmd).caution(fmt.Sprintf("Fabric dependency conflict detected; resolving alternative releases (attempt %d/%d)", i+1, attempts))
		if err := executeRequests(cmd, p, nil, changeOptions{exclusions: excluded, outputToStderr: true}); err != nil {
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
