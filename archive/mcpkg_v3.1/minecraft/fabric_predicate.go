package minecraft

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Predicate evaluates Fabric extended-SemVer range declarations. Alternatives
// are OR-ed; terms separated by spaces are AND-ed. Unsupported metadata is
// deliberately classified as unknown rather than inventing compatibility.
func Predicate(actual string, alternatives []string) (matches, known bool) {
	unknown := false
	for _, alternative := range alternatives {
		match, certain := predicateTerms(actual, alternative)
		if certain && match {
			return true, true
		}
		if !certain {
			unknown = true
		}
	}
	return false, !unknown
}

func predicateTerms(actual, value string) (bool, bool) {
	terms := strings.Fields(value)
	if len(terms) == 0 {
		return false, false
	}
	unknown := false
	for _, term := range terms {
		match, certain := predicateTerm(actual, term)
		if certain && !match {
			return false, true
		}
		if !certain {
			unknown = true
		}
	}
	return !unknown, !unknown
}

func predicateTerm(actual, term string) (bool, bool) {
	if term == "*" {
		return true, true
	}
	op, expected := "=", term
	for _, prefix := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(term, prefix) {
			op = prefix
			expected = strings.TrimPrefix(term, prefix)
			break
		}
	}
	if expected == "" {
		return false, false
	}
	if op == "=" {
		if _, wild := wildcardPrefix(expected); wild {
			return matchWildcard(actual, expected)
		}
	}
	actualVer, actualOK := parseExtendedVersion(actual)
	expectedVer, expectedOK := parseExtendedVersion(expected)
	if !actualOK || !expectedOK {
		if op == "=" || op == "^" || op == "~" {
			return actual == expected, true
		}
		return false, false
	}
	cmp := compareExtended(actualVer, expectedVer)
	switch op {
	case "=":
		return cmp == 0, true
	case ">":
		return cmp > 0, true
	case ">=":
		return cmp >= 0, true
	case "<":
		return cmp < 0, true
	case "<=":
		return cmp <= 0, true
	case "^", "~":
		if cmp < 0 {
			return false, true
		}
		component := 0
		if op == "~" && len(expectedVer.numbers) > 1 {
			component = 1
		}
		upper := append([]uint64(nil), expectedVer.numbers[:component+1]...)
		if upper[component] == math.MaxUint64 {
			return false, false
		}
		upper[component]++
		for i := component + 1; i < len(upper); i++ {
			upper[i] = 0
		}
		return compareExtended(actualVer, extendedVersion{numbers: upper, prePresent: true}) < 0, true
	}
	return false, false
}

var extendedPattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)*)(?:-([0-9A-Za-z.-]*))?(?:\+([0-9A-Za-z.-]+))?$`)

type extendedVersion struct {
	numbers    []uint64
	prerelease string
	prePresent bool
}

func parseExtendedVersion(version string) (extendedVersion, bool) {
	parts := extendedPattern.FindStringSubmatch(version)
	if parts == nil {
		return extendedVersion{}, false
	}
	base := strings.Split(parts[1], ".")
	result := extendedVersion{numbers: make([]uint64, len(base)), prerelease: parts[2]}
	result.prePresent = strings.Contains(strings.SplitN(version, "+", 2)[0], "-")
	for i, part := range base {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return extendedVersion{}, false
		}
		result.numbers[i] = n
	}
	return result, true
}

func compareExtended(a, b extendedVersion) int {
	for i := 0; i < len(a.numbers) || i < len(b.numbers); i++ {
		var x, y uint64
		if i < len(a.numbers) {
			x = a.numbers[i]
		}
		if i < len(b.numbers) {
			y = b.numbers[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	if !a.prePresent && !b.prePresent {
		return 0
	}
	if !a.prePresent {
		return 1
	}
	if !b.prePresent {
		return -1
	}
	if a.prerelease == b.prerelease {
		return 0
	}
	if a.prerelease == "" {
		return -1
	}
	if b.prerelease == "" {
		return 1
	}
	x, y := strings.Split(a.prerelease, "."), strings.Split(b.prerelease, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		lhs, le := strconv.ParseUint(x[i], 10, 64)
		rhs, re := strconv.ParseUint(y[i], 10, 64)
		if le == nil && re == nil {
			if lhs < rhs {
				return -1
			}
			return 1
		}
		if le == nil {
			return -1
		}
		if re == nil {
			return 1
		}
		if x[i] < y[i] {
			return -1
		}
		return 1
	}
	if len(x) < len(y) {
		return -1
	}
	if len(x) > len(y) {
		return 1
	}
	return 0
}

// wildcardPrefix checks that an X-range has at least one numeric prefix part.
func wildcardPrefix(expected string) (string, bool) {
	parts := strings.Split(expected, ".")
	first := -1
	for i, part := range parts {
		if part == "x" || part == "X" || part == "*" {
			if first < 0 {
				first = i
			}
			continue
		}
		if first >= 0 {
			return "", false
		}
	}
	if first < 1 {
		return "", false
	}
	prefix := strings.Join(parts[:first], ".")
	_, ok := parseExtendedVersion(prefix)
	return prefix, ok
}

func matchWildcard(actual, expected string) (bool, bool) {
	prefix, ok := wildcardPrefix(expected)
	if !ok {
		return false, false
	}
	v, certain := parseExtendedVersion(actual)
	if !certain {
		// Non-semantic versions cannot fall in a numeric wildcard range.
		return false, true
	}
	base, ok := parseExtendedVersion(prefix)
	if !ok {
		return false, false
	}
	upper := append([]uint64(nil), base.numbers...)
	last := len(upper) - 1
	if upper[last] == math.MaxUint64 {
		return false, false
	}
	upper[last]++
	lower := extendedVersion{numbers: base.numbers, prePresent: true}
	ceiling := extendedVersion{numbers: upper, prePresent: true}
	return compareExtended(v, lower) >= 0 && compareExtended(v, ceiling) < 0, true
}

func compareFabricVersions(actual, expected string) (int, bool) {
	a, ok := parseExtendedVersion(actual)
	if !ok {
		return 0, false
	}
	b, ok := parseExtendedVersion(expected)
	if !ok {
		return 0, false
	}
	return compareExtended(a, b), true
}
