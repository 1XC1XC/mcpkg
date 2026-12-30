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
	var output bytes.Buffer
	path, err := LaunchWithLog(context.Background(), t.TempDir(), []string{"/bin/sh", "-c", "echo 'HARD_DEP iris 1 {depends sodium @ [0.9.x]}' >&2; exit 1"}, &output)
	if path == "" || err == nil {
		t.Fatalf("expected command failure with capture: %q %v", path, err)
	}
	defer os.Remove(path)
	issues, diagErr := Diagnose(path)
	if diagErr != nil || len(issues) != 1 || issues[0].TargetMod != "sodium" {
		t.Fatalf("captured issue: %+v %v", issues, diagErr)
	}
	if !strings.Contains(output.String(), "sodium") {
		t.Fatalf("not streamed: %s", output.String())
	}
}
