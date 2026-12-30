package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/spf13/cobra"
)

const (
	colorAccent  = "\x1b[38;2;121;184;223m"
	colorMuted   = "\x1b[38;2;163;163;163m"
	colorSuccess = "\x1b[38;2;131;201;154m"
	colorWarning = "\x1b[38;2;227;197;107m"
	colorFailure = "\x1b[38;2;223;133;133m"
	colorReset   = "\x1b[0m"
)

type display struct {
	out   io.Writer
	rich  bool
	color bool
}

func newDisplay(cmd *cobra.Command) display {
	return displayFor(cmd.OutOrStdout(), stringFlag(cmd, "color"))
}

func errorDisplay(cmd *cobra.Command) display {
	return displayFor(cmd.ErrOrStderr(), stringFlag(cmd, "color"))
}

func displayFor(out io.Writer, colorMode string) display {
	file, ok := out.(*os.File)
	terminal := ok && isTerminalFile(file)
	rich := colorMode == "always" || terminal && os.Getenv("CI") == "" && os.Getenv("TERM") != "dumb" && colorMode != "never"
	color := rich && terminal && os.Getenv("TERM") != "dumb" && os.Getenv("NO_COLOR") == "" && os.Getenv("CLICOLOR") != "0"
	return display{out: out, rich: rich, color: color}
}

var ansiStyle = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func padCells(value string, width int) string {
	return value + strings.Repeat(" ", max(0, width-uniseg.StringWidth(ansiStyle.ReplaceAllString(value, ""))))
}

var colors = map[string][2]string{colorSuccess: {"114", "32"}, colorAccent: {"110", "36"}, colorFailure: {"174", "31"}, colorWarning: {"179", "33"}, colorMuted: {"248", "37"}}

func terminalStyle(code string) string {
	if ct := os.Getenv("COLORTERM"); ct == "truecolor" || ct == "24bit" || strings.Contains(os.Getenv("TERM"), "direct") {
		return code
	}
	pair, ok := colors[code]
	if !ok {
		return code
	}
	if strings.Contains(os.Getenv("TERM"), "256color") {
		return "\x1b[38;5;" + pair[0] + "m"
	}
	return "\x1b[" + pair[1] + "m"
}

func (d display) tableRow(width int, values ...string) {
	for i, value := range values {
		values[i] = singleLine(value)
	}
	if d.rich {
		d.row(width, values...)
		return
	}
	fmt.Fprintln(d.out, strings.Join(values, "  "))
}

func (d display) paint(code, value string) string {
	if !d.color || value == "" || code == "" {
		return value
	}
	return terminalStyle(code) + value + colorReset
}

func (d display) heading(title string) {
	if !d.rich {
		return
	}
	label := strings.ToUpper(singleLine(title))
	fmt.Fprintf(d.out, "\n  %s  %s\n\n", d.paint(colorAccent, "◆"), d.paint(colorAccent, label))
}

func (d display) field(label, value string) {
	label, value = terminalText(label), terminalText(value)
	if !d.rich {
		fmt.Fprintf(d.out, "%s: %s\n", label, value)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(colorMuted, padCells(label, 20)), value)
}

// displayPath shortens home-owned paths only; persisted paths remain absolute.
func displayPath(path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	home = filepath.Clean(home)
	clean := filepath.Clean(path)
	if clean == home {
		return "~"
	}
	if strings.HasPrefix(clean, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(clean, home)
	}
	return path
}

func (d display) pathField(label, path string) {
	d.field(label, displayPath(path))
}

func (d display) success(message string) {
	d.message(colorSuccess, "✓", message)
}

func (d display) note(message string) {
	d.message(colorAccent, "ⓘ", message)
}

func (d display) caution(message string) {
	d.message(colorWarning, "⚠", message)
}

func (d display) message(color, marker, message string) {
	message = terminalText(message)
	if !d.rich {
		fmt.Fprintln(d.out, message)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(color, marker), message)
}

func (d display) columns(width int, headings ...string) {
	if !d.rich {
		return
	}
	fmt.Fprint(d.out, "  ")
	for i, heading := range headings {
		if i > 0 {
			fmt.Fprint(d.out, "  ")
		}
		if i == len(headings)-1 {
			fmt.Fprint(d.out, d.paint(colorMuted, heading))
			continue
		}
		fmt.Fprint(d.out, d.paint(colorMuted, padCells(heading, width)))
	}
	fmt.Fprintln(d.out)
}

func (d display) row(width int, values ...string) {
	if !d.rich {
		return
	}
	fmt.Fprint(d.out, "  ")
	for i, value := range values {
		value = terminalText(value)
		if i > 0 {
			fmt.Fprint(d.out, "  ")
		}
		if i == len(values)-1 {
			fmt.Fprint(d.out, value)
			continue
		}
		fmt.Fprint(d.out, padCells(value, width))
	}
	fmt.Fprintln(d.out)
}

func terminalText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, value)
}

func (d display) endSection() {
	if d.rich {
		fmt.Fprintln(d.out)
	}
}

func singleLine(value string) string {
	return strings.Join(strings.Fields(terminalText(value)), " ")
}
