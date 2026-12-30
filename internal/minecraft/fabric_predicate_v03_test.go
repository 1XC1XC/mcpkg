package minecraft

import "testing"

func TestFabricExtendedRanges(t *testing.T) {
	cases := []struct {
		actual, predicate string
		match             bool
	}{
		{"26.3", "26.3.x", true},
		{"26.3.0", "26.3.x", true},
		{"26.3.1", "26.3.x", true},
		{"26.3-beta.1", "26.3.x", true},
		{"26.4-alpha.1", "26.3.x", false},
		{"26.3", "26.3.0", true},
		{"26.3.1", "~26.3", true},
		{"26.4", "~26.3", false},
		{"26.8", "^26.3", true},
		{"27.0", "^26.3", false},
		{"0.9.4-beta.2", "<0.9.4", true},
		{"0.9.4-beta.2", "<=0.9.4-beta.1", false},
		{"0.9.4+mc26.3", "0.9.4+mc26.2", true},
		{"26.3", "26.3.x >=26.3", true},
	}
	for _, c := range cases {
		actual, known := Predicate(c.actual, []string{c.predicate})
		if !known || actual != c.match {
			t.Errorf("%q satisfies %q: got %t/%t want %t", c.actual, c.predicate, actual, known, c.match)
		}
	}
}
