package cli

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func runCommand(args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	cmd := newRoot()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	prepareCommands(cmd)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestCommandHelpAndFlags(t *testing.T) {
	root := newRoot()
	prepareCommands(root)
	checkCommandHelp(t, root, nil)
}

func checkCommandHelp(t *testing.T, cmd *cobra.Command, parent []string) {
	t.Helper()
	args := append(append([]string(nil), parent...), cmd.Name())
	if len(parent) == 0 && cmd.Name() == "mcpkg" {
		args = nil
	}
	t.Run(cmd.CommandPath(), func(t *testing.T) {
		out, _, err := runCommand(append(append([]string(nil), args...), "--help")...)
		if err != nil || !strings.Contains(out, "Usage:") || !strings.Contains(out, cmd.CommandPath()) {
			t.Fatalf("help: %v\n%s", err, out)
		}
		cmd.InitDefaultHelpFlag()
		flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
		flags.AddFlagSet(cmd.LocalFlags())
		flags.AddFlagSet(cmd.InheritedFlags())
		flags.VisitAll(func(flag *pflag.Flag) {
			if flag.Hidden {
				return
			}
			if !strings.Contains(out, "--"+flag.Name) {
				t.Errorf("help omits --%s", flag.Name)
			}
			options := append(append([]string(nil), args...), "--"+flag.Name+"="+flag.DefValue, "--help")
			verifyHelpFlag(t, options, flag)
		})
	})
	for _, child := range cmd.Commands() {
		if !child.Hidden {
			checkCommandHelp(t, child, args)
		}
	}
}

func verifyHelpFlag(t *testing.T, args []string, flag *pflag.Flag) {
	t.Helper()
	if _, _, err := runCommand(args...); err != nil {
		t.Errorf("cannot parse --%s: %v", flag.Name, err)
	}
	if flag.Shorthand != "" {
		args[len(args)-2] = "-" + flag.Shorthand + "=" + flag.DefValue
		if _, _, err := runCommand(args...); err != nil {
			t.Errorf("cannot parse -%s: %v", flag.Shorthand, err)
		}
	}
}

func TestArgumentErrorsProvideContext(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"md"}, "Did you mean \"mod\""},
		{[]string{"profile", "shwo"}, "Did you mean \"show\""},
		{[]string{"completion", "invalid"}, "unknown command"},
		{[]string{"mod", "add"}, "mcpkg mod add PROJECT[@VERSION]"},
		{[]string{"mod", "add", "x", "--unknown"}, "mcpkg mod add --help"},
		{[]string{"profile", "create", "a", "b"}, "mcpkg profile create [NAME]"},
		{[]string{"profile", "rename", "old"}, "mcpkg profile rename OLD NEW"},
		{[]string{"profile", "show", "one", "-p", "two"}, "unknown shorthand flag"},
		{[]string{"mod", "search", "--compatible", "--limit", "0", "test"}, "search limit"},
		{[]string{"mod", "search", " "}, "cannot be blank"},
		{[]string{"mod", "show", "test", "--changelog"}, "requires NAME@VERSION"},
		{[]string{"mod", "add", "test@1", "--version", "2"}, "conflicting version"},
		{[]string{"mod", "add", "test", "--select", "--no-input"}, "use NAME@VERSION"},
		{[]string{"launch"}, "launcher command after --"},
		{[]string{"relaunch", "game", "--", "args"}, "put the launcher command"},
		{[]string{"launch", "--attempts", "2", "--", "game"}, "requires --auto-repair"},
		{[]string{"launch", "--auto-repair", "--attempts", "0", "--", "game"}, "between 1 and 8"},
		{[]string{"launch", "--retry", "--auto-repair", "--", "game"}, "cannot be combined"},
		{[]string{"version", "--color", "blue"}, "--color must be"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			out, stderr, err := runCommand(tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" || stderr != "" {
				t.Fatalf("stdout=%q stderr=%q error=%v, want %q", out, stderr, err, tc.want)
			}
		})
	}
}

func TestProfileWorkflow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	game := t.TempDir()
	if err := os.Mkdir(filepath.Join(game, "mods"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"profile", "create", "--name", "first", "-m", "1.21", "--dir", game, "--no-input"},
		{"profile", "list"},
		{"profile", "select", "first"},
		{"profile", "show"},
		{"profile", "rename", "first", "default"},
		{"mod", "list", "--audit", "--orphans"},
		{"mod", "upgrade"},
		{"mod", "repair"},
		{"profile", "remove", "default"},
		{"version"},
		{"--version"},
		{"help", "mod", "repair"},
		{"completion", "bash"},
		{"completion", "fish", "--no-descriptions"},
		{"completion", "powershell"},
		{"completion", "zsh"},
	} {
		out, _, err := runCommand(args...)
		if err != nil || out == "" || strings.Contains(out, "\x1b[") {
			t.Fatalf("%v: stdout=%q error=%v", args, out, err)
		}
	}
	if _, err := os.Stat(game); err != nil {
		t.Fatal(err)
	}
}

func TestNumberedSelectionAndConfirmation(t *testing.T) {
	var out bytes.Buffer
	cmd := newRoot()
	cmd.SetOut(&out)
	reader := bufio.NewReader(strings.NewReader("0\nwrong\n2\nmaybe\nyes\nq\n"))
	choices := []string{"first", "second\x1b[2J"}
	index, err := selectOption(cmd, reader, "Select a mod", choices)
	if err != nil || index != 1 {
		t.Fatalf("index=%d error=%v", index, err)
	}
	approved, err := confirm(cmd, reader)
	if err != nil || !approved {
		t.Fatalf("approved=%v error=%v", approved, err)
	}
	if _, err := selectOption(cmd, reader, "Select a mod", choices); !errors.Is(err, errCancelled) {
		t.Fatalf("cancel: %v", err)
	}
	if text := out.String(); strings.Contains(text, "\x1b") || strings.Count(text, "Choose a number") != 2 {
		t.Fatalf("unexpected menu output %q", text)
	}
}
