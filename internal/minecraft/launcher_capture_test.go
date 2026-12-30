package minecraft

import (
	"bytes"
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestLaunchWithLogCapturesOnlyCurrentProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture requires Unix")
	}
	var output, stderr bytes.Buffer
	launcher := LauncherCommand{
		Directory: t.TempDir(), Output: &output, Errors: &stderr,
		Args: []string{"/bin/sh", "-c", "echo 'HARD_DEP iris 1 {depends sodium @ [0.9.x]}' >&2; exit 1"},
	}
	path, err := launcher.RunWithLog(context.Background())
	if path == "" || err == nil {
		t.Fatalf("expected command failure with capture: %q %v", path, err)
	}
	defer os.Remove(path)
	issues, diagErr := Diagnose(path)
	if diagErr != nil || len(issues) != 1 || issues[0].TargetMod != "sodium" {
		t.Fatalf("captured issue: %+v %v", issues, diagErr)
	}
	if output.Len() != 0 || !strings.Contains(stderr.String(), "sodium") {
		t.Fatalf("stdout=%q stderr=%q", output.String(), stderr.String())
	}
}
