package modrinth

import "strings"

// MatchesRelease distinguishes Modrinth version IDs, release labels and a
// developer's semantic version embedded in the project's release label.
// A numeric request must align with an entire delimited version component.
func MatchesRelease(label, requested string) bool {
	if label == requested {
		return true
	}
	if requested == "" {
		return false
	}
	if strings.HasPrefix(label, requested+"+") || strings.HasPrefix(label, requested+"-") {
		return true
	}
	for _, prefix := range []string{"-", "_"} {
		piece := prefix + requested
		if strings.HasSuffix(label, piece) {
			return true
		}
		for _, suffix := range []string{"-", "+", "_"} {
			if strings.Contains(label, piece+suffix) {
				return true
			}
		}
	}
	return false
}
