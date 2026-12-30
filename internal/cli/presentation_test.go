package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestDisplayModes(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "1")
	var buffer bytes.Buffer
	displayFor(&buffer, "auto").tableRow(24, "name\x1b", "two\nlines")
	if got := buffer.String(); got != "name  two lines\n" {
		t.Fatalf("plain row %q", got)
	}
	buffer.Reset()
	displayFor(&buffer, "always").heading("sample")
	if got := buffer.String(); strings.Contains(got, "\x1b") || !strings.Contains(got, "SAMPLE") {
		t.Fatalf("forced color %q", got)
	}
	buffer.Reset()
	displayFor(&buffer, "never").success("done")
	if got := buffer.String(); got != "done\n" {
		t.Fatalf("color disabled %q", got)
	}
}

func TestProfileSelectionPersistsAcrossInvocations(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range []string{"first", "second"} {
		if _, _, err := runCommand("profile", "create", name, "--mc", "1.21", "--dir", t.TempDir(), "--no-input"); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := runCommand("profile", "show", "--no-input")
	if err == nil || !strings.Contains(err.Error(), "profile select") || out != "" {
		t.Fatalf("stdout=%q error=%v", out, err)
	}
	runExpect(t, "Active profile: second", "profile", "select", "second")
	runExpect(t, "second (active)", "profile", "list")
	runExpect(t, "second:", "profile", "show")
	runExpect(t, "Renamed", "profile", "rename", "second", "renamed")
	runExpect(t, "renamed (active)", "profile", "list")
	runExpect(t, "Removed", "profile", "rm", "renamed")
	if _, _, err := runCommand("mod", "list"); err == nil || !strings.Contains(err.Error(), "profile select") {
		t.Fatal(err)
	}
	out, _, err = runCommand("__complete", "profile", "show", "fi")
	if err != nil || !strings.HasPrefix(out, "first\n") || strings.Contains(out, "renamed") {
		t.Fatalf("completion=%q error=%v", out, err)
	}
}

func TestContextualVersion(t *testing.T) {
	for label, want := range map[string]string{
		"3.0.2":                     "3.0.2",
		"3.2.3+Fabric":              "3.2.3",
		"1.18.0+26.4-fabric":        "1.18.0",
		"mc26.4-0.27.0-fabric":      "0.27.0",
		"0.4.2-alpha.0.159+26.4":    "0.4.2-alpha.0.159",
		"mc26.4-rc-2-0.4.2-alpha.1": "mc26.4-rc-2-0.4.2-alpha.1",
		"1.2.3+universal":           "1.2.3+universal",
		"1.2.3+26.4-rc-2":           "1.2.3+26.4-rc-2",
	} {
		if got := contextualVersion(label, "26.4", "fabric"); got != want {
			t.Errorf("%s: got %s, want %s", label, got, want)
		}
	}
}

func TestReleaseColorAndColumnWidth(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	d := display{color: true}
	for _, tc := range []struct{ version, channel, want string }{
		{"1.2", "beta", "1.2 " + colorWarning + "(beta)" + colorReset},
		{"2-alpha.1", "alpha", "2-" + colorWarning + "alpha.1" + colorReset},
		{"3-beta", "release", "3-beta"},
	} {
		if got := releaseLabel(d, tc.version, tc.channel); got != tc.want {
			t.Errorf("%s / %s: %q", tc.version, tc.channel, got)
		}
	}
	label := d.paint(colorAccent, "界e\u0301")
	if got := padCells(label, 5); got != label+"  " {
		t.Errorf("padded label %q", got)
	}
}
