package minecraft

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Issue struct {
	Type   string
	Detail string
}

var patterns = []struct {
	kind string
	expr *regexp.Regexp
}{
	{"dependency", regexp.MustCompile(`(?i)(requires .+|could not find required mod|missing dependency)`)},
	{"incompatibility", regexp.MustCompile(`(?i)(incompatible mod set|conflicting mods|is incompatible with)`)},
	{"crash", regexp.MustCompile(`(?i)(mod resolution encountered an incompatible mod set|caused by:|exception in thread)`)},
}

func Diagnose(path string) ([]Issue, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var issues []Issue
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	seen := make(map[string]bool)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) > 500 {
			line = line[:500]
		}
		if seen[line] {
			continue
		}
		issue, recognized := classifyIssue(line)
		if !recognized {
			continue
		}
		issues = append(issues, issue)
		seen[line] = true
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
