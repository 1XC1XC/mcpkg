package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"mcpkg/minecraft"
)

func promptInstance(cmd *cobra.Command, reader *bufio.Reader) (minecraft.Instance, error) {
	out := cmd.OutOrStdout()
	view := newDisplay(cmd)
	if view.rich {
		view.heading("Minecraft Instance Configuration")
	} else {
		fmt.Fprint(out, "\nMinecraft Instance Configuration\n\n")
	}
	launchers := availableLaunchers(out)
	if len(launchers) == 0 {
		return promptManualInstance(cmd, reader)
	}
	for {
		choices := make([]string, 0, len(launchers)+1)
		for _, launcher := range launchers {
			choices = append(choices, launcher.Name)
		}
		choices = append(choices, "Other / Manual path")
		selected, err := selectOption(cmd, reader, "Select Launcher:", choices)
		if err != nil {
			return minecraft.Instance{}, err
		}
		if selected == len(launchers) {
			instance, err := promptManualInstance(cmd, reader)
			if errors.Is(err, errCancelled) {
				continue
			}
			return instance, err
		}
		instance, err := promptLauncherInstance(cmd, reader, launchers[selected])
		if errors.Is(err, errCancelled) {
			continue
		}
		return instance, err
	}
}

func availableLaunchers(out interface{ Write([]byte) (int, error) }) []minecraft.Launcher {
	var found []minecraft.Launcher
	for _, launcher := range minecraft.DiscoverLaunchers() {
		instances, err := minecraft.ScanInstances(launcher)
		if err != nil {
			fmt.Fprintf(out, "Skipping %s (%s): %v\n", launcher.Name, launcher.Root, err)
			continue
		}
		if len(instances) > 0 {
			found = append(found, launcher)
		}
	}
	return found
}

func promptLauncherInstance(cmd *cobra.Command, reader *bufio.Reader, launcher minecraft.Launcher) (minecraft.Instance, error) {
	out := cmd.OutOrStdout()
	instances, err := minecraft.ScanInstances(launcher)
	if err != nil {
		return minecraft.Instance{}, err
	}
	for {
		choices := make([]string, 0, len(instances)+2)
		for _, instance := range instances {
			choices = append(choices, instance.Name)
		}
		choices = append(choices, "Other / Manual path", "← Back to launchers")
		selected, err := selectOption(cmd, reader, "Select Instance:", choices)
		if err != nil {
			return minecraft.Instance{}, err
		}
		if selected == len(instances)+1 {
			return minecraft.Instance{}, errCancelled
		}
		if selected == len(instances) {
			instance, err := promptManualInstance(cmd, reader)
			if errors.Is(err, errCancelled) {
				continue
			}
			return instance, err
		}
		instance := instances[selected]
		view := newDisplay(cmd)
		if view.rich {
			view.heading("Selected / " + launcher.Name + " / " + instance.Name)
		} else {
			fmt.Fprintf(out, "\nSelected: %s / %s\n", launcher.Name, instance.Name)
		}
		confirmed, err := confirmInstance(cmd, reader, instance)
		if err != nil {
			return minecraft.Instance{}, err
		}
		if confirmed {
			return instance, nil
		}
	}
}

func promptManualInstance(cmd *cobra.Command, reader *bufio.Reader) (minecraft.Instance, error) {
	out := cmd.OutOrStdout()
	for {
		raw, err := prompt(out, reader, "Minecraft game directory or instance root [~/.minecraft]: ")
		if err != nil {
			return minecraft.Instance{}, err
		}
		if strings.EqualFold(raw, "q") {
			return minecraft.Instance{}, errCancelled
		}
		if raw == "" {
			raw = "~/.minecraft"
		}
		path, err := minecraft.GameDir(raw)
		if err != nil {
			newDisplay(cmd).caution(err.Error())
			continue
		}
		instance, err := minecraft.ResolveInstanceRoot(path)
		if err != nil && (filepath.Base(path) == ".minecraft" || filepath.Base(path) == "minecraft") {
			parent, parentErr := minecraft.ResolveInstanceRoot(filepath.Dir(path))
			if parentErr == nil && parent.GameDir == path {
				instance, err = parent, nil
			}
		}
		if err != nil {
			instance = minecraft.Instance{
				LauncherID: "other", LauncherName: "Other", Name: filepath.Base(path),
				InstanceDir: path, GameDir: path,
			}
		}
		confirmed, err := confirmInstance(cmd, reader, instance)
		if err != nil {
			return minecraft.Instance{}, err
		}
		if confirmed {
			return instance, nil
		}
		return minecraft.Instance{}, errCancelled
	}
}

func confirmInstance(cmd *cobra.Command, reader *bufio.Reader, instance minecraft.Instance) (bool, error) {
	view := newDisplay(cmd)
	if view.rich {
		view.pathField("Instance directory", instance.InstanceDir)
		view.pathField("Minecraft directory", instance.GameDir)
		fmt.Fprintln(view.out)
	} else {
		fmt.Fprintf(view.out, "Instance Directory:  %s\nMinecraft Directory: %s\n\n", displayPath(instance.InstanceDir), displayPath(instance.GameDir))
	}
	return confirm(view.out, reader)
}
