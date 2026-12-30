package minecraft

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiagnose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "latest.log")
	if err := os.WriteFile(path, []byte("[main] Incompatible mod set!\nrequires Fabric API\nrequires Fabric API\n"), 0600); err != nil {
		t.Fatal(err)
	}
	issues, err := Diagnose(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 {
		t.Fatalf("expected 2 unique issues; got %d", len(issues))
	}
}
