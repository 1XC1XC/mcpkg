package cli

import (
	"fmt"
	"github.com/rivo/uniseg"
	"os"
	"strings"
)

func (b *searchBrowser) draw(out *os.File) error {
	width, height := terminalSize(out)
	var frame strings.Builder
	view := newDisplay(b.cmd)
	view.out = &frame
	fmt.Fprint(&frame, "\x1b[H\x1b[2J")
	line := func(prefix, color, value string) {
		fmt.Fprintln(&frame, prefix+view.paint(color, fitLine(value, width-uniseg.StringWidth(prefix)-1)))
	}
	line("  ", colorAccent, "Modrinth search  /  "+b.searchContext())
	rows := max(1, height-5)
	switch {
	case b.page == nil:
		line("  ", colorMuted, b.status)
	case b.detail:
		b.drawDetail(line, max(1, width-3), rows)
	default:
		b.drawResults(line, rows, width)
	}
	_, err := out.WriteString(strings.TrimSuffix(frame.String(), "\n"))
	return err
}

func (b *searchBrowser) drawResults(line func(string, string, string), rows, width int) {
	result := b.page.result
	if len(result.Hits) == 0 {
		line("  ", colorMuted, "No results on this page.")
	} else {
		line("  ", colorMuted, searchRange(result))
	}
	line("", "", "")
	count := min(rows, len(result.Hits))
	start := min(max(0, b.page.selected-count/2), len(result.Hits)-count)
	for i, hit := range result.Hits[start : start+count] {
		label := hit.Title
		if label == "" {
			label = hit.Slug
		} else if hit.Slug != "" && !strings.EqualFold(hit.Title, hit.Slug) {
			label += "  ·  " + hit.Slug
		}
		if i+start == b.page.selected {
			line(" >  ", colorAccent, label)
			continue
		}
		line("    ", "", label)
	}
	line("  ", colorWarning, b.status)
	controls := "↑/↓ Move   Enter Details   ←/→ Page   q Quit"
	if width < 57 {
		controls = "q Quit  ↑↓ Move  ↵ Open  ←→ Page"
	}
	line("  ", colorMuted, controls)
}

func (b *searchBrowser) drawDetail(line func(string, string, string), width, rows int) {
	hit := b.hit()
	line("  ", colorAccent, hit.Title+"  /  "+hit.Slug)
	line("  ", colorMuted, b.profileContext())
	var lines []string
	if check := b.checks[searchHitID(hit)]; check != "" {
		lines = appendWrapped(lines, check, width)
		lines = appendWrapped(lines, "Based on Minecraft version and loader. Dependencies are checked during install.", width)
	}
	lines = append(lines, "")
	for _, field := range searchHitFields(hit) {
		lines = appendWrapped(lines, field[0]+": "+field[1], width)
	}
	b.scroll = min(b.scroll, max(0, len(lines)-rows))
	for _, value := range lines[b.scroll:min(len(lines), b.scroll+rows)] {
		line("  ", "", value)
	}
	line("  ", colorWarning, b.status)
	controls := "←/Backspace Results   ↑/↓ Scroll   q Quit"
	if width < 51 {
		controls = "q Quit  ← Back  ↑↓ Scroll"
	}
	line("  ", colorMuted, controls)
}

// Truncate only at grapheme boundaries.
func fitLine(value string, width int) string {
	value = singleLine(value)
	if width <= 0 {
		return ""
	}
	end := lineEnd(value, width)
	if end == len(value) {
		return value
	}
	return value[:lineEnd(value, width-1)] + "~"
}

func appendWrapped(lines []string, value string, width int) []string {
	value = singleLine(value)
	for value != "" {
		end := lineEnd(value, width)
		if end == len(value) || end == 0 {
			return append(lines, fitLine(value, width))
		}
		if space := strings.LastIndexByte(value[:end+1], ' '); space > 0 {
			end = space
		}
		lines = append(lines, value[:end])
		value = strings.TrimLeft(value[end:], " ")
	}
	return lines
}

func lineEnd(value string, width int) int {
	clusters := uniseg.NewGraphemes(value)
	for clusters.Next() {
		width -= clusters.Width()
		if width < 0 {
			start, _ := clusters.Positions()
			return start
		}
	}
	return len(value)
}
