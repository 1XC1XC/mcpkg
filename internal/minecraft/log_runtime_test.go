package minecraft

import (
	"strings"
	"testing"
)

func TestFabricStructuredDiagnostic(t *testing.T) {
	// Extracted from a published Fabric Loader 0.20.1 Minecraft 26.3 log.
	source := `[19:49:51] [main/INFO]: Immediate reason: [HARD_DEP iris 1.11.7+mc26.3 {depends sodium @ [0.9.x]}, NEG_HARD_DEP sodium 0.9.3+mc26.3 {breaks iris @ [<=1.12.0]}, ROOT_FORCELOAD_SINGLE iris 1.11.7+mc26.3]`
	got, err := DiagnoseReader(strings.NewReader(source))
	if err != nil || len(got) != 2 {
		t.Fatalf("issues: %+v / %v", got, err)
	}
	if got[0].SourceMod != "iris" || got[0].TargetMod != "sodium" || got[0].Predicate != "0.9.x" {
		t.Fatalf("required: %+v", got[0])
	}
	if got[1].SourceMod != "sodium" || got[1].TargetMod != "iris" || got[1].Relation != "breaks" {
		t.Fatalf("incompatible: %+v", got[1])
	}
}
