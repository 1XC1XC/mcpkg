package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

const (
	colorAccent  = "\x1b[1;36m"
	colorMuted   = "\x1b[2m"
	colorSuccess = "\x1b[1;32m"
	colorWarning = "\x1b[1;33m"
	colorReset   = "\x1b[0m"
)

var colorMode string

type display struct {
	out   io.Writer
	rich  bool
	color bool
}

func newDisplay(cmd *cobra.Command) display {
	return newDisplayForWriter(cmd.OutOrStdout())
}

func newDisplayForWriter(out io.Writer) display {
	if colorMode == "always" {
		return display{out: out, rich: true, color: true}
	}
	if colorMode == "never" || os.Getenv("CI") != "" {
		return display{out: out}
	}
	if os.Getenv("TERM") == "dumb" {
		return display{out: out}
	}
	file, ok := out.(*os.File)
	if !ok || !isTerminalFile(file) {
		return display{out: out}
	}
	color := os.Getenv("NO_COLOR") == "" && os.Getenv("CLICOLOR") != "0" && os.Getenv("TERM") != "dumb"
	return display{out: out, rich: true, color: color}
}

func isTerminalFile(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (d display) paint(code, value string) string {
	if !d.color {
		return value
	}
	return code + value + colorReset
}

func (d display) heading(title string) {
	if !d.rich {
		return
	}
	label := strings.ToUpper(title) + "  ·  mcpkg v" + Version
	fmt.Fprintf(d.out, "\n  %s  %s\n", d.paint(colorAccent, "◆"), d.paint(colorAccent, label))
	fmt.Fprintf(d.out, "  %s\n\n", d.paint(colorMuted, strings.Repeat("─", max(46, utf8.RuneCountInString(label)))))
}

func (d display) field(label, value string) {
	if !d.rich {
		fmt.Fprintf(d.out, "%s: %s\n", label, value)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(colorMuted, fmt.Sprintf("%-20s", label)), value)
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
	if !d.rich {
		fmt.Fprintln(d.out, message)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(colorSuccess, "✓"), message)
}

func (d display) note(message string) {
	if !d.rich {
		fmt.Fprintln(d.out, message)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(colorMuted, "·"), message)
}

func (d display) caution(message string) {
	if !d.rich {
		fmt.Fprintln(d.out, message)
		return
	}
	fmt.Fprintf(d.out, "  %s  %s\n", d.paint(colorWarning, "!"), message)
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
		fmt.Fprint(d.out, d.paint(colorMuted, fmt.Sprintf("%-*s", width, heading)))
	}
	fmt.Fprintln(d.out)
}

func (d display) row(width int, values ...string) {
	if !d.rich {
		return
	}
	fmt.Fprint(d.out, "  ")
	for i, value := range values {
		if i > 0 {
			fmt.Fprint(d.out, "  ")
		}
		if i == len(values)-1 {
			fmt.Fprint(d.out, value)
			continue
		}
		fmt.Fprintf(d.out, "%-*s", width, value)
	}
	fmt.Fprintln(d.out)
}
