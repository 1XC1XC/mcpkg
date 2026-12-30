package modrinth

import "testing"

func TestReleaseLabelMatch(t *testing.T) {
	cases := []struct {
		label, request string
		match          bool
	}{
		{"mc26.3-0.9.2-fabric", "0.9.2", true},
		{"0.9.2+mc26.3", "0.9.2", true},
		{"mc26.3-0.9.20-fabric", "0.9.2", false},
		{"mc26.3-0.9.2-beta.1-fabric", "0.9.2-beta.1", true},
		{"mc26.3-0.9.2-beta.1-fabric", "0.9.2", true},
		{"mc26.3-0.9.2-fabric", "26.3", false},
	}
	for _, c := range cases {
		if got := MatchesRelease(c.label, c.request); got != c.match {
			t.Errorf("%q @ %q: %t", c.label, c.request, got)
		}
	}
}
