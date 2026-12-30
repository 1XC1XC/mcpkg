package minecraft

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

type Issue struct {
	Type      string
	Detail    string
	SourceMod string // Fabric mod ID imposing the constraint
	TargetMod string // Fabric mod ID being constrained
	Predicate string // Literal Fabric predicate from an observed loader diagnostic
	Relation  string // depends or breaks
}

// The structured reason format is evidenced by real Fabric Loader 0.20.1
// output. The original log line is preserved for debugging and provenance.
var constraintReason = regexp.MustCompile(`(?:NEG_HARD_DEP|HARD_DEP)\s+([A-Za-z0-9._-]+)\s+\S+\s+\{(depends|breaks)\s+([A-Za-z0-9._-]+)\s+@\s+\[([^\]]+)\]\}`)
var incompatLine = regexp.MustCompile(`(?i)Mod '[^']+' \(([a-z0-9._-]+)\).* is incompatible with .* of mod '[^']+' \(([a-z0-9._-]+)\)`)
var requireLine = regexp.MustCompile(`(?i)Mod '[^']+' \(([a-z0-9._-]+)\).* requires .* of (?:mod )?'[^']+' \(([a-z0-9._-]+)\)`)

var patterns = []struct {
	kind string
	expr *regexp.Regexp
}{
	{"dependency", regexp.MustCompile(`(?i)(requires .+|could not find required mod|missing dependency)`)},
	{"incompatibility", regexp.MustCompile(`(?i)(incompatible mod set|conflicting mods|is incompatible with|incompatible mods found)`)},
	{"crash", regexp.MustCompile(`(?i)(caused by:|exception in thread|mixin apply failed)`)},
}

func Diagnose(path string) ([]Issue, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return DiagnoseReader(file)
}

func DiagnoseReader(input io.Reader) ([]Issue, error) {
	var issues []Issue
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	seen := make(map[string]bool)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) > 4000 {
			line = line[:4000]
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		reasons := constraintReason.FindAllStringSubmatch(line, -1)
		for _, reason := range reasons {
			kind := "dependency"
			if reason[2] == "breaks" {
				kind = "incompatibility"
			}
			issues = append(issues, Issue{
				Type: kind, Detail: line, SourceMod: reason[1],
				TargetMod: reason[3], Predicate: reason[4], Relation: reason[2],
			})
		}
		if len(reasons) > 0 {
			continue
		}
		issue, recognized := classifyIssue(line)
		if !recognized {
			continue
		}
		if groups := incompatLine.FindStringSubmatch(line); groups != nil {
			issue.SourceMod, issue.TargetMod, issue.Relation = groups[1], groups[2], "breaks"
		}
		if groups := requireLine.FindStringSubmatch(line); groups != nil {
			issue.SourceMod, issue.TargetMod, issue.Relation = groups[1], groups[2], "depends"
		}
		issues = append(issues, issue)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan log: %w", err)
	}
	return issues, nil
}

func classifyIssue(line string) (Issue, bool) {
	for _, pattern := range patterns {
		if pattern.expr.MatchString(line) {
			return Issue{Type: pattern.kind, Detail: line}, true
		}
	}
	return Issue{}, false
}
