package minecraft

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// FabricMod preserves local metadata provenance. Fabric IDs are not Modrinth
// project IDs, and version predicates refer to Fabric mod versions.
type FabricMod struct {
	ID          string              `json:"id"`
	Version     string              `json:"version"`
	Environment string              `json:"environment"`
	Depends     map[string][]string `json:"-"`
	Breaks      map[string][]string `json:"-"`
	Recommends  map[string][]string `json:"-"`
	Suggests    map[string][]string `json:"-"`
	Conflicts   map[string][]string `json:"-"`
	Provides    []string            `json:"provides"`
	Nested      []string            `json:"-"`
}

// ReadFabricMod inspects only the JAR root and never extracts archive contents.
// A missing metadata file is reported as unknown, not as evidence of compatibility.
func ReadFabricMod(path string) (FabricMod, error) {
	stat, err := os.Lstat(path)
	if err != nil {
		return FabricMod{}, err
	}
	if !stat.Mode().IsRegular() {
		return FabricMod{}, fmt.Errorf("non-regular JAR: %s", path)
	}
	jar, err := zip.OpenReader(path)
	if err != nil {
		return FabricMod{}, fmt.Errorf("read JAR %s: %w", path, err)
	}
	defer jar.Close()
	for _, item := range jar.File {
		if item.Name != "fabric.mod.json" {
			continue
		}
		if item.UncompressedSize64 > 1<<20 || !item.Mode().IsRegular() {
			return FabricMod{}, errors.New("unsafe fabric.mod.json archive member")
		}
		stream, err := item.Open()
		if err != nil {
			return FabricMod{}, err
		}
		data, err := io.ReadAll(io.LimitReader(stream, 1<<20+1))
		stream.Close()
		if err != nil {
			return FabricMod{}, err
		}
		if len(data) > 1<<20 {
			return FabricMod{}, errors.New("fabric.mod.json exceeds 1 MiB")
		}
		var raw struct {
			ID          string                     `json:"id"`
			Version     string                     `json:"version"`
			Environment string                     `json:"environment"`
			Depends     map[string]json.RawMessage `json:"depends"`
			Breaks      map[string]json.RawMessage `json:"breaks"`
			Recommends  map[string]json.RawMessage `json:"recommends"`
			Suggests    map[string]json.RawMessage `json:"suggests"`
			Conflicts   map[string]json.RawMessage `json:"conflicts"`
			Provides    []string                   `json:"provides"`
			Jars        []struct {
				File string `json:"file"`
			} `json:"jars"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return FabricMod{}, err
		}
		if raw.ID == "" || raw.Version == "" {
			return FabricMod{}, errors.New("fabric.mod.json lacks mod ID or version")
		}
		mod := FabricMod{ID: raw.ID, Version: raw.Version, Environment: raw.Environment, Provides: raw.Provides}
		if mod.Depends, err = parsePredicates(raw.Depends); err != nil {
			return FabricMod{}, err
		}
		if mod.Breaks, err = parsePredicates(raw.Breaks); err != nil {
			return FabricMod{}, err
		}
		if mod.Recommends, err = parsePredicates(raw.Recommends); err != nil {
			return FabricMod{}, err
		}
		if mod.Suggests, err = parsePredicates(raw.Suggests); err != nil {
			return FabricMod{}, err
		}
		if mod.Conflicts, err = parsePredicates(raw.Conflicts); err != nil {
			return FabricMod{}, err
		}
		for _, nested := range raw.Jars {
			mod.Nested = append(mod.Nested, nested.File)
		}
		return mod, nil
	}
	return FabricMod{}, errors.New("JAR has no root fabric.mod.json")
}

func parsePredicates(raw map[string]json.RawMessage) (map[string][]string, error) {
	result := make(map[string][]string)
	for id, value := range raw {
		var one string
		if err := json.Unmarshal(value, &one); err == nil {
			result[id] = []string{one}
			continue
		}
		var many []string
		if err := json.Unmarshal(value, &many); err != nil || len(many) == 0 {
			return nil, fmt.Errorf("invalid Fabric version predicate for %s", id)
		}
		result[id] = many
	}
	return result, nil
}

// Predicate checks supported Fabric version predicates. An unrecognized form
// returns known=false, so callers cannot mistake missing semantics for a match.
// Multiple alternative strings are OR-ed; space-separated terms are AND-ed.
func Predicate(actual string, alternatives []string) (matches, known bool) {
	unknown := false
	for _, alternative := range alternatives {
		matches, known := predicateTerms(actual, alternative)
		if known && matches {
			return true, true
		}
		if !known {
			unknown = true
		}
	}
	if unknown {
		return false, false
	}
	return false, true
}

func predicateTerms(actual, value string) (bool, bool) {
	terms := strings.Fields(value)
	if len(terms) == 0 {
		return false, false
	}
	for _, term := range terms {
		match, known := predicateTerm(actual, term)
		if !known {
			return false, false
		}
		if !match {
			return false, true
		}
	}
	return true, true
}

var versionToken = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func predicateTerm(actual, term string) (bool, bool) {
	if term == "*" {
		return true, true
	}
	operator, expected := "=", term
	for _, op := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(term, op) {
			operator, expected = op, strings.TrimPrefix(term, op)
			break
		}
	}
	if expected == "" {
		return false, false
	}
	if operator == "=" {
		if expected == actual {
			return true, true
		}
		if strings.HasSuffix(expected, ".x") || strings.HasSuffix(expected, ".*") {
			prefix := expected[:len(expected)-1]
			return strings.HasPrefix(actual, prefix), true
		}
		// Fabric 0.9.x-style wildcard matches are explicit, not semantic comparisons.
		if !versionToken.MatchString(expected) || !versionToken.MatchString(actual) {
			return false, true // opaque strings support exact equality
		}
	}
	if operator == "^" || operator == "~" {
		return false, false
	} // not guaranteed by Fabric spec
	compare, ok := compareFabricVersions(actual, expected)
	if !ok {
		return false, false
	}
	switch operator {
	case "=":
		return compare == 0, true
	case ">=":
		return compare >= 0, true
	case "<=":
		return compare <= 0, true
	case ">":
		return compare > 0, true
	case "<":
		return compare < 0, true
	}
	return false, false
}

func compareFabricVersions(actual, expected string) (int, bool) {
	// Build metadata does not change semantic-version ordering.
	a := strings.SplitN(actual, "+", 2)[0]
	b := strings.SplitN(expected, "+", 2)[0]
	// Prerelease ordering is not implemented here: classify as undetermined.
	if strings.ContainsAny(a+b, "-_") {
		return 0, false
	}
	if !versionToken.MatchString(a) || !versionToken.MatchString(b) {
		return 0, false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	n := len(x)
	if len(y) > n {
		n = len(y)
	}
	for i := 0; i < n; i++ {
		var lhs, rhs uint64
		var err error
		if i < len(x) {
			lhs, err = strconv.ParseUint(x[i], 10, 64)
			if err != nil {
				return 0, false
			}
		}
		if i < len(y) {
			rhs, err = strconv.ParseUint(y[i], 10, 64)
			if err != nil {
				return 0, false
			}
		}
		if lhs < rhs {
			return -1, true
		}
		if lhs > rhs {
			return 1, true
		}
	}
	return 0, true
}
