package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func isInteractive(cmd *cobra.Command) bool {
	input, inputOK := cmd.InOrStdin().(*os.File)
	output, outputOK := cmd.OutOrStdout().(*os.File)
	if !inputOK || !outputOK || os.Getenv("CI") != "" {
		return false
	}
	return isTerminalFile(input) && isTerminalFile(output)
}

func newReader(cmd *cobra.Command) *bufio.Reader {
	return bufio.NewReader(cmd.InOrStdin())
}

func promptProfile(cmd *cobra.Command, name, version, directory string) (string, string, string, error) {
	var err error
	reader := newReader(cmd)
	name, version, err = promptProfileDetailsWithReader(cmd, reader, name, version)
	if err != nil {
		return "", "", "", err
	}
	if directory == "" {
		selected, selectionErr := promptInstance(cmd, reader)
		if selectionErr != nil {
			return "", "", "", selectionErr
		}
		directory = selected.GameDir
	}
	return name, version, directory, nil
}

func promptProfileDetails(cmd *cobra.Command, name, version string) (string, string, error) {
	return promptProfileDetailsWithReader(cmd, newReader(cmd), name, version)
}

func promptProfileDetailsWithReader(cmd *cobra.Command, reader *bufio.Reader, name, version string) (string, string, error) {
	out := cmd.OutOrStdout()
	newDisplay(cmd).heading("Create Fabric profile")
	var err error
	if name == "" {
		name, err = prompt(out, reader, "Profile name: ")
		if err != nil {
			return "", "", err
		}
	}
	if version == "" {
		version, err = promptVersion(out, reader, cmd.Context())
	}
	return name, version, err
}

func prompt(out io.Writer, reader *bufio.Reader, label string) (string, error) {
	view := newDisplayForWriter(out)
	if view.rich {
		label = "  " + view.paint(colorAccent, "?") + " " + label
	}
	if _, err := fmt.Fprint(out, label); err != nil {
		return "", err
	}
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, io.EOF) && answer == "" {
		return "", errors.New("input ended before profile creation was complete")
	}
	return strings.TrimSpace(answer), nil
}

// promptVersion accepts a menu number or a manually entered Minecraft version.
func promptVersion(out io.Writer, reader *bufio.Reader, parent context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	versions, err := client.GameVersions(ctx)
	if err != nil {
		return prompt(out, reader, "Minecraft version: ")
	}
	choices := make([]string, 0, 8)
	for _, version := range versions {
		if version.Type != "release" || len(choices) >= 8 {
			continue
		}
		choices = append(choices, version.Version)
	}
	if len(choices) == 0 {
		return prompt(out, reader, "Minecraft version: ")
	}
	view := newDisplayForWriter(out)
	if view.rich {
		view.note("Select a recent release or enter any Minecraft version")
	} else {
		fmt.Fprintln(out, "Minecraft versions (or enter another version):")
	}
	for i, version := range choices {
		fmt.Fprintf(out, "  %s %s\n", view.paint(colorAccent, fmt.Sprintf("%d)", i+1)), version)
	}
	answer, err := prompt(out, reader, "Version [number or version]: ")
	if err != nil {
		return "", err
	}
	index, err := strconv.Atoi(answer)
	if err == nil && index > 0 && index <= len(choices) {
		return choices[index-1], nil
	}
	return answer, nil
}
