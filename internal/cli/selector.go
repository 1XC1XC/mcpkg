package cli

import (
	"bufio"
	"errors"
	"fmt"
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
		fmt.Fprintf(view.out, "%s: %s %s\n", title, view.paint(colorAccent, "❯"), terminalText(choices[0]))
		return 0, nil
	}
	if index, supported, err := selectTTY(cmd, reader, title, choices); supported {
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
		fmt.Fprintf(out, "  %s %s\n", view.paint(colorAccent, fmt.Sprintf("%d)", i+1)), terminalText(choice))
	}
	for {
		answer, err := prompt(cmd, reader, "Selection [number, q to cancel]: ")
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

func confirm(cmd *cobra.Command, reader *bufio.Reader) (bool, error) {
	for {
		answer, err := prompt(cmd, reader, "Confirm selection? [Y/n] ")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "", "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		case "q":
			return false, errCancelled
		default:
			newDisplay(cmd).caution("Enter y or n to confirm, or q to cancel.")
		}
	}
}

const (
	keyUp = 256 + iota
	keyDown
	keyRight
	keyLeft
	keyPageUp
	keyPageDown
)

func readTerminalKey(reader *bufio.Reader) (int, error) {
	key, err := reader.ReadByte()
	if err != nil || key != 27 {
		return int(key), err
	}
	prefix, err := reader.ReadByte()
	if err != nil {
		return 0, err
	}
	if prefix != '[' && prefix != 'O' {
		return int(prefix), nil
	}
	for length := 0; length < 16; length++ {
		code, err := reader.ReadByte()
		if err != nil {
			return 0, err
		}
		if code >= 'A' && code <= 'D' {
			return keyUp + int(code-'A'), nil
		}
		if code == '~' {
			return 0, nil
		}
		if length == 0 && (code == '5' || code == '6') {
			end, err := reader.ReadByte()
			if end == '~' {
				return keyPageUp + int(code-'5'), err
			}
			return 0, err
		}
		if code >= 0x40 {
			return 0, nil
		}
	}
	return 0, nil
}
