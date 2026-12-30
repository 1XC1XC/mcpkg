//go:build linux

package cli

import (
	"bufio"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
)

func isTerminalFile(file *os.File) bool {
	_, tty := terminalAttributes(file)
	return tty
}

func terminalAttributes(file *os.File) (syscall.Termios, bool) {
	var attributes syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&attributes)))
	return attributes, errno == 0
}

func selectTTY(cmd *cobra.Command, reader *bufio.Reader, title string, choices []string) (int, bool, error) {
	index := 0
	supported, err := withTerminalKeys(cmd, func(out *os.File) error {
		var err error
		index, err = readSelection(out, newDisplay(cmd), reader, title, choices)
		return err
	})
	return index, supported, err
}

func withTerminalKeys(cmd *cobra.Command, run func(*os.File) error) (bool, error) {
	if !isInteractive(cmd) {
		return false, nil
	}
	in := cmd.InOrStdin().(*os.File)
	out := cmd.OutOrStdout().(*os.File)
	fd := in.Fd()
	original, tty := terminalAttributes(in)
	if !tty {
		return false, nil
	}
	raw := original
	raw.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&raw)))
	if errno != 0 {
		return false, nil
	}
	defer syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&original)))
	return true, run(out)
}

func readSelection(out *os.File, view display, reader *bufio.Reader, title string, choices []string) (int, error) {
	index := 0
	fmt.Fprintf(out, "\n%s\n%s\n", view.paint(colorAccent, "  "+title), view.paint(colorMuted, "  ↑/↓ navigate   Enter select   q cancel"))
	drawOptions(out, view, choices, index, false)
	for {
		key, err := readTerminalKey(reader)
		if err != nil {
			return -1, fmt.Errorf("read selection: %w", err)
		}
		switch key {
		case 'q', 3, 4:
			fmt.Fprintln(out)
			return -1, errCancelled
		case '\r', '\n':
			fmt.Fprintln(out)
			return index, nil
		case 'j', keyDown:
			index = (index + 1) % len(choices)
		case 'k', keyUp:
			index = (index + len(choices) - 1) % len(choices)

		}
		drawOptions(out, view, choices, index, true)
	}
}

func terminalSize(file *os.File) (int, int) {
	var size struct{ rows, columns, x, y uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	if errno != 0 || size.columns == 0 || size.rows == 0 {
		return 80, 24
	}
	return int(size.columns), int(size.rows)
}

func drawOptions(out *os.File, view display, choices []string, selected int, replace bool) {
	const visibleRows = 10
	rows := min(visibleRows, len(choices))
	start := min(max(0, selected-rows/2), len(choices)-rows)
	if replace {
		fmt.Fprintf(out, "\x1b[%dA", rows)
	}
	for i, label := range choices[start : start+rows] {
		label = terminalText(label)
		marker := " "
		if start+i == selected {
			marker = view.paint(colorAccent, "❯")
			label = view.paint(colorAccent, label)
		}
		fmt.Fprintf(out, "\r\x1b[2K  %s %s\n", marker, label)
	}
}
