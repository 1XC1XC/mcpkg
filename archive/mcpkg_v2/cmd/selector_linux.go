//go:build linux

package cmd

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
)

func selectTTY(cmd *cobra.Command, title string, choices []string) (int, bool, error) {
	in, ok := cmd.InOrStdin().(*os.File)
	if !ok || !isInteractive(cmd) {
		return 0, false, nil
	}
	out, ok := cmd.OutOrStdout().(*os.File)
	if !ok {
		return 0, false, nil
	}
	if !isTerminalFile(out) {
		return 0, false, nil
	}
	fd := in.Fd()
	var original syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&original)))
	if errno != 0 {
		return 0, false, nil
	}
	raw := original
	raw.Lflag &^= syscall.ICANON | syscall.ECHO
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&raw)))
	if errno != 0 {
		return 0, false, nil
	}
	defer syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&original)))
	index := 0
	view := newDisplay(cmd)
	fmt.Fprintf(out, "\n%s\n%s\n", view.paint(colorAccent, "  "+title), view.paint(colorMuted, "  ↑/↓ navigate   Enter select   q cancel"))
	drawOptions(out, view, choices, index, false)
	var key [3]byte
	for {
		n, err := in.Read(key[:1])
		if err != nil || n != 1 {
			return -1, true, fmt.Errorf("read selection: %w", err)
		}
		switch key[0] {
		case 'q', 3:
			fmt.Fprintln(out)
			return -1, true, errCancelled
		case '\r', '\n':
			fmt.Fprintln(out)
			return index, true, nil
		case 'j':
			index = (index + 1) % len(choices)
		case 'k':
			index = (index + len(choices) - 1) % len(choices)
		case 27:
			if _, err := in.Read(key[1:2]); err != nil || key[1] != '[' {
				continue
			}
			if _, err := in.Read(key[2:3]); err != nil {
				continue
			}
			switch key[2] {
			case 'A':
				index = (index + len(choices) - 1) % len(choices)
			case 'B':
				index = (index + 1) % len(choices)
			}
		}
		drawOptions(out, view, choices, index, true)
	}
}

func drawOptions(out *os.File, view display, choices []string, selected int, replace bool) {
	if replace {
		fmt.Fprintf(out, "\x1b[%dA", len(choices))
	}
	for i, label := range choices {
		marker := " "
		if i == selected {
			marker = view.paint(colorAccent, "❯")
			label = view.paint(colorAccent, label)
		}
		fmt.Fprintf(out, "\r\x1b[2K  %s %s\n", marker, label)
	}
}
