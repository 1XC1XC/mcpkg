package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var errCancelled = errors.New("selection cancelled")

// selectOption offers arrow navigation on supported terminals, with a numbered fallback.
func selectOption(cmd *cobra.Command, reader *bufio.Reader, title string, choices []string) (int, error) {
	if len(choices) == 0 {
		return -1, errors.New("no choices available")
	}
	if len(choices) == 1 {
		view := newDisplay(cmd)
		fmt.Fprintf(view.out, "%s: %s %s\n", title, view.paint(colorAccent, "❯"), choices[0])
		return 0, nil
	}
	if index, supported, err := selectTTY(cmd, title, choices); supported {
		return index, err
	}
	out := cmd.OutOrStdout()
	view := newDisplay(cmd)
	if view.rich {
		fmt.Fprintln(out, view.paint(colorAccent, title))
	} else {
		fmt.Fprintln(out, title)
	}
	for i, choice := range choices {
		fmt.Fprintf(out, "  %s %s\n", view.paint(colorAccent, fmt.Sprintf("%d)", i+1)), choice)
	}
	for {
		answer, err := prompt(out, reader, "Selection [number, q to cancel]: ")
		if err != nil {
			return -1, err
		}
		if strings.EqualFold(answer, "q") {
			return -1, errCancelled
		}
		index, err := strconv.Atoi(answer)
		if err == nil && index > 0 && index <= len(choices) {
			return index - 1, nil
		}
		fmt.Fprintln(out, "Choose a number from the displayed list.")
	}
}

func confirm(out io.Writer, reader *bufio.Reader) (bool, error) {
	answer, err := prompt(out, reader, "Confirm selection? [Y/n] ")
	if err != nil {
		return false, err
	}
	switch strings.ToLower(answer) {
	case "", "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	default:
		return false, errors.New("enter y or n to confirm")
	}
}
