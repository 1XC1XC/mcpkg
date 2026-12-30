package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestDisplayModes(t *testing.T) {
	previous := colorMode
	t.Cleanup(func() { colorMode = previous })
	t.Setenv("CI", "")
	var output bytes.Buffer

	colorMode = "auto"
	plain := newDisplayForWriter(&output)
	plain.heading("Profiles")
	plain.success("Created Testing")
	if output.String() != "Created Testing\n" {
		t.Fatalf("redirected output must stay clean: %q", output.String())
	}

	colorMode = "always"
	output.Reset()
	rich := newDisplayForWriter(&output)
	rich.heading("Profiles")
	rich.field("Minecraft", "26.3")
	rich.success("Created Testing")
	if !strings.Contains(output.String(), "\x1b[") || !strings.Contains(output.String(), "Minecraft") {
		t.Fatalf("explicit styling missing: %q", output.String())
	}

	colorMode = "never"
	output.Reset()
	quiet := newDisplayForWriter(&output)
	quiet.field("Minecraft", "26.3")
	quiet.success("Created Testing")
	if strings.Contains(output.String(), "\x1b[") || output.String() != "Minecraft: 26.3\nCreated Testing\n" {
		t.Fatalf("plain mode must not decorate output: %q", output.String())
	}
}

func TestRichTablesAlign(t *testing.T) {
	previous := colorMode
	t.Cleanup(func() { colorMode = previous })
	colorMode = "always"
	var output bytes.Buffer
	view := newDisplayForWriter(&output)
	view.columns(12, "PROJECT", "VERSION", "VERSION ID")
	view.row(12, "sodium", "1.2.3", "xyz")

	text := output.String()
	if !strings.Contains(text, "  sodium        1.2.3") {
		t.Fatalf("columns do not align: %q", text)
	}
}
