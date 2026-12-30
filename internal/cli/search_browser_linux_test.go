//go:build linux

package cli

import (
	"fmt"
	"io"
	"mcpkg/internal/mods"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestSearchBrowserPTY(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, _, err := runCommand("profile", "create", "test", "--mc", "1.21", "--dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	runExpect(t, "Active profile: test", "profile", "select", "test")
	first, second, releases := 0, 0, 0
	mockSearchClient(t, func(req *http.Request) (int, string) {
		q := req.URL.Query()
		switch req.URL.Path {
		case "/v2/search":
			if q.Get("limit") != "5" || q.Get("query") != "test mods" || q.Get("index") != "downloads" || !strings.Contains(q.Get("facets"), "versions:1.21") {
				t.Errorf("search parameters: %s", req.URL.RawQuery)
			}
			if q.Get("offset") == "0" {
				first++
				return 200, `{"hits":[{"slug":"first","title":"First"},{"slug":"second","title":"Second","project_id":"second-id","description":"A focused preview"}],"total_hits":7}`
			}
			second++
			if second == 1 {
				return 503, ""
			}
			return 200, `{"hits":[{"slug":"last","title":"Last"}],"total_hits":7}`
		case "/v2/project/second-id/version":
			releases++
			if q.Get("loaders") != `["fabric"]` || q.Get("game_versions") != `["1.21"]` {
				t.Errorf("release parameters: %s", req.URL.RawQuery)
			}
			return 200, `[{"version_number":"v2","files":[{"filename":"fixture.jar"}],"version_type":"release","game_versions":["1.21"],"loaders":["fabric"]}]`
		default:
			t.Errorf("unexpected request %s", req.URL.Path)
			return 404, ""
		}
	})

	master, slave := openSearchPTY(t)
	original, _ := terminalAttributes(slave)
	cmd := newRoot()
	cmd.SetArgs([]string{"mod", "search", "test", "mods", "--sort", "downloads", "--compatible", "--color", "never"})
	cmd.SetIn(slave)
	cmd.SetOut(slave)
	cmd.SetErr(slave)
	done := make(chan error, 1)
	go func() { done <- cmd.Execute() }()
	exerciseBrowser(t, master)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("browser did not exit")
	}
	current, _ := terminalAttributes(slave)
	if current != original || first != 1 || second != 2 || releases != 1 {
		t.Fatalf("restored=%t requests=%d/%d/%d", current == original, first, second, releases)
	}
}

func exerciseBrowser(t *testing.T, master *os.File) {
	t.Helper()
	exerciseTerminal(t, master, []struct{ want, key string }{
		{"Showing 1–2 of 7", "\x1b[B\r"},
		{"Preferred stable release: v2", "\x7f"},
		{">  Second", "\x1b[C"},
		{"Could not load results", "\x1b[6~"},
		{"Showing 6–6 of 7", "\x1b[D"},
		{">  Second", "\r"},
		{"Preferred stable release: v2", "\x03"},
		{"\x1b[?1049l", ""},
	})
}

func exerciseTerminal(t *testing.T, master *os.File, steps []struct{ want, key string }) {
	t.Helper()
	buffer := make([]byte, 4096)
	remaining := ""
	for _, step := range steps {
		if err := master.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		for !strings.Contains(remaining, step.want) {
			n, err := master.Read(buffer)
			if err != nil {
				t.Fatalf("waiting for %q: %v, output %q", step.want, err, remaining)
			}
			remaining += string(buffer[:n])
		}
		_, remaining, _ = strings.Cut(remaining, step.want)
		if _, err := io.WriteString(master, step.key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInteractiveProfileSelection(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("CI", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range []string{"alpha", "beta"} {
		runExpect(t, "Created", "profile", "create", name, "--mc", "1.21", "--dir", t.TempDir())
	}
	master, slave := openSearchPTY(t)
	cmd := newRoot()
	cmd.SetArgs([]string{"profile", "select", "--color", "never"})
	cmd.SetIn(slave)
	cmd.SetOut(slave)
	cmd.SetErr(slave)
	done := make(chan error, 1)
	go func() { done <- cmd.Execute() }()
	exerciseTerminal(t, master, []struct{ want, key string }{
		{"beta", "\x1b[B\r"},
		{"Active profile: beta", ""},
	})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("selector did not exit")
	}
	runExpect(t, "beta (active)", "profile", "list")
}

func openSearchPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("PTY unavailable: %v", err)
	}
	t.Cleanup(func() { master.Close() })
	var unlock, number uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		t.Fatal(errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&number))); errno != 0 {
		t.Fatal(errno)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { slave.Close() })
	return master, slave
}

func TestUpgradeStagePTY(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CI", "")
	t.Setenv("CLICOLOR", "1")
	master, slave := openSearchPTY(t)
	cmd := newRoot()
	cmd.SetIn(slave)
	cmd.SetOut(slave)
	ui := newUpgradeUI(cmd)
	ui.download([]mods.Planned{{Slug: "sodium"}}, []upgradeRow{{name: "sodium", status: statusUpgrading}})
	defer ui.fail()
	exerciseTerminal(t, master, []struct{ want, key string }{{colorAccent + "ⓘ", ""}, {"Download", ""}, {colorAccent + "⬆", ""}})
	ui.transfer("sodium", 24, 100, false)
	exerciseTerminal(t, master, []struct{ want, key string }{{colorAccent + "━━━╸", ""}, {"24%", ""}})
	ui.transfer("sodium", 100, 100, true)
	ui.finish()
	exerciseTerminal(t, master, []struct{ want, key string }{{colorSuccess + "✓", ""}, {"100%", ""}})
}
