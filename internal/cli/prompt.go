package cli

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
	if !inputOK || !outputOK || os.Getenv("CI") != "" || os.Getenv("TERM") == "dumb" || boolFlag(cmd, "no-input") {
		return false
	}
	return isTerminalFile(input) && isTerminalFile(output)
}

func newReader(cmd *cobra.Command) *bufio.Reader {
	return bufio.NewReader(cmd.InOrStdin())
}

func prompt(cmd *cobra.Command, reader *bufio.Reader, label string) (string, error) {
	view := newDisplay(cmd)
	if view.rich {
		label = "  " + view.paint(colorAccent, "?") + " " + label
	}
	if _, err := fmt.Fprint(view.out, label); err != nil {
		return "", err
	}
	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if errors.Is(err, io.EOF) && answer == "" {
		return "", errors.New("input ended before a response was received")
	}
	return strings.TrimSpace(answer), nil
}

// promptVersion accepts a menu number or a manually entered Minecraft version.
func promptVersion(cmd *cobra.Command, reader *bufio.Reader) (string, error) {
	ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Second)
	defer cancel()
	versions, err := client.GameVersions(ctx)
	if err != nil {
		return prompt(cmd, reader, "Minecraft version: ")
	}
	choices := make([]string, 0, 8)
	for _, version := range versions {
		if version.Type != "release" || len(choices) >= 8 {
			continue
		}
		choices = append(choices, version.Version)
	}
	if len(choices) == 0 {
		return prompt(cmd, reader, "Minecraft version: ")
	}
	view := newDisplay(cmd)
	if view.rich {
		view.note("Select a recent release or enter any Minecraft version")
	} else {
		fmt.Fprintln(view.out, "Minecraft versions (or enter another version):")
	}
	for i, version := range choices {
		fmt.Fprintf(view.out, "  %s %s\n", view.paint(colorAccent, fmt.Sprintf("%d)", i+1)), version)
	}
	answer, err := prompt(cmd, reader, "Version [number or version]: ")
	if err != nil {
		return "", err
	}
	index, err := strconv.Atoi(answer)
	if err == nil && index > 0 && index <= len(choices) {
		return choices[index-1], nil
	}
	return answer, nil
}
