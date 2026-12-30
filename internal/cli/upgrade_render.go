package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/rivo/uniseg"
)

type upgradeStatus uint8

const (
	statusUnchanged upgradeStatus = iota // Byte-only progress event.
	statusUnqueued
	statusQueued
	statusResolving
	statusAdding
	statusUpgrading
	statusComplete
	statusFailed
)

var upgradeSymbols = [...]struct{ glyph, color string }{
	statusUnqueued:  {"◌", colorMuted},
	statusQueued:    {"○", colorMuted},
	statusResolving: {"⇧", colorAccent},
	statusAdding:    {"✚", colorAccent},
	statusUpgrading: {"⬆", colorAccent},
	statusComplete:  {"✓", colorSuccess},
	statusFailed:    {"✕", colorFailure},
}

type upgradeRow struct {
	name, current, target string
	status                upgradeStatus
	received, total       int64
}

type upgradeStage struct {
	ui            *upgradeUI
	title         string
	rows          []upgradeRow
	events        chan upgradeRow
	done          chan struct{}
	previous      []string
	width, height int
}

func (u *upgradeUI) start(title string, rows []upgradeRow) {
	s := &upgradeStage{ui: u, title: title, rows: rows}
	u.stage = s
	if u.file == nil {
		return
	}
	fmt.Fprintf(u.file, "\n  %s  %s\n\n", u.view.paint(colorAccent, "ⓘ"), title)
	s.draw(false)
}

func (s *upgradeStage) mark(status upgradeStatus) {
	for i := range s.rows {
		s.rows[i].status = status
	}
	if s.ui.file != nil && status != statusComplete {
		s.draw(false)
	}
}

func (s *upgradeStage) listen() {
	s.events = make(chan upgradeRow, 64)
	s.done = make(chan struct{})
	go s.render()
}

func (s *upgradeStage) join() {
	if s.events == nil {
		return
	}
	close(s.events)
	<-s.done
	s.events = nil
}

// Only this goroutine owns rows while workers are publishing events.
func (s *upgradeStage) render() {
	defer close(s.done)
	index := make(map[string]int, len(s.rows))
	for i, r := range s.rows {
		index[r.name] = i
	}
	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	dirty := false
	for {
		select {
		case event, ok := <-s.events:
			if !ok {
				return
			}
			i, known := index[event.name]
			// Speculative dependencies enter only with the final plan.
			if !known {
				continue
			}
			r := &s.rows[i]
			if event.status != statusUnchanged {
				r.status = event.status
			}
			r.received, r.total = event.received, event.total
			dirty = true
		case <-ticker.C:
			if s.ui.file == nil {
				continue
			}
			w, h := terminalSize(s.ui.file)
			if dirty || w != s.width || h != s.height {
				s.draw(false)
				dirty = false
			}
		}
	}
}

func (u *upgradeUI) finish() {
	s := u.stage
	s.join()
	if u.file != nil {
		s.draw(true)
	} else {
		s.summary()
	}
	u.stage = nil
}

func (s *upgradeStage) summary() {
	d := s.ui.view
	fmt.Fprintln(d.out, s.title)
	for _, r := range s.rows {
		detail := r.target
		if s.title == "Queue" && r.current != "" && r.current != r.target {
			detail = r.current + " → " + r.target
		}
		if s.title == "Installation" {
			detail = strings.TrimSpace(r.current + " → " + r.target)
		}
		fmt.Fprintln(d.out, strings.TrimSpace(upgradeSymbols[r.status].glyph+" "+singleLine(r.name)+"  "+detail))
	}
}

// The cursor rests below the live rows. Rewrite only changed lines, never
// erase to end of screen. Stream the full list at the boundary for scrollback.
func (s *upgradeStage) draw(final bool) {
	file := s.ui.file
	w, h := terminalSize(file)
	// A terminal may crop instead of reflowing. Never move above the
	// number of lines this stage actually owns.
	if w != s.width || h != s.height {
		s.previous = make([]string, min(len(s.previous), h-1))
	}
	s.width, s.height = w, h
	n := len(s.rows)
	if !final {
		n = min(n, max(0, h-2))
	}
	columns := s.ui.columns
	if columns.name == 0 {
		columns = measureUpgrade(s.rows)
	}
	columns = columns.fit(w)
	lines := make([]string, 0, n+1)
	for _, r := range s.rows[:n] {
		lines = append(lines, columns.line(s.ui.view, s.title, r, w))
	}
	if n < len(s.rows) && h > 1 {
		lines = append(lines, clipLabel(fmt.Sprintf("    … %d more", len(s.rows)-n), w-1))
	}
	s.writeLines(lines)
}

func (s *upgradeStage) writeLines(lines []string) {
	var frame strings.Builder
	old := len(s.previous)
	for i := 0; i < old; i++ {
		if i < len(lines) && lines[i] == s.previous[i] {
			continue
		}
		fmt.Fprintf(&frame, "\x1b[%dA\r\x1b[2K", old-i)
		if i < len(lines) {
			frame.WriteString(lines[i])
		}
		fmt.Fprintf(&frame, "\r\x1b[%dB", old-i)
	}
	if old > len(lines) {
		fmt.Fprintf(&frame, "\x1b[%dA", old-len(lines))
	}
	for i := old; i < len(lines); i++ {
		fmt.Fprintln(&frame, lines[i])
	}
	if frame.Len() > 0 {
		fmt.Fprint(s.ui.file, frame.String())
	}
	s.previous = lines
}

type upgradeColumns struct{ name, info, version int }

func cells(s string) int { return uniseg.StringWidth(ansiStyle.ReplaceAllString(s, "")) }

func measureUpgrade(rows []upgradeRow) upgradeColumns {
	c := upgradeColumns{info: 21}
	for _, r := range rows {
		c.name = max(c.name, cells(singleLine(r.name)))
		c.info = max(c.info, cells(r.current)+4)
		c.version = max(c.version, cells(r.current), cells(r.target))
	}
	return c
}

func (c upgradeColumns) fit(width int) upgradeColumns {
	// Four spaces, symbol and space, two 2-cell gutters, one spare cell.
	available := max(1, width-11)
	c.info = min(c.info, max(7, available-c.name-c.version))
	c.name = min(c.name, max(1, available-c.info-min(c.version, available/3)))
	return c
}

func (c upgradeColumns) line(d display, title string, r upgradeRow, width int) string {
	name := fitLine(r.name, c.name)
	symbol := upgradeSymbols[r.status]
	prefix := "    " + padCells(d.paint(symbol.color, symbol.glyph), 1) + " " + padCells(name, c.name)
	info, version := "", r.target
	switch title {
	case "Queue":
		if r.current != "" && r.current != r.target {
			info = clipLabel(r.current, c.info-4) + " " + d.paint(colorAccent, "→")
		}
	case "Download":
		info = progressBar(d, r, c.info-6)
	case "Installation":
		info = padCells(clipLabel(r.current, c.info-4), c.info-4) + "   " + d.paint(colorAccent, "→")
	}
	line := strings.TrimRight(prefix+"  "+padCells(info, c.info)+"  "+version, " ")
	return clipLabel(line, width-1)
}

func clipLabel(value string, width int) string {
	if cells(value) <= width {
		return value
	}
	plain := ansiStyle.ReplaceAllString(value, "")
	if width < 1 {
		return ""
	}
	return plain[:lineEnd(plain, width-1)] + "~"
}

func progressBar(d display, r upgradeRow, width int) string {
	if r.status == statusComplete {
		return d.paint(colorSuccess, strings.Repeat("━", width)) + "  100%"
	}
	if r.total <= 0 {
		size := float64(r.received)
		units := "BKMG"
		unit := 0
		for size >= 1024 && unit < len(units)-1 {
			size /= 1024
			unit++
		}
		return d.paint(colorMuted, strings.Repeat("─", width)) + fmt.Sprintf(" %4d%c", int(size), units[unit])
	}
	fraction := min(1.0, float64(r.received)/float64(r.total))
	halves := int(fraction * float64(width*2))
	fill := strings.Repeat("━", halves/2)
	if halves%2 != 0 {
		fill += "╸"
	}
	return d.paint(colorAccent, fill) + d.paint(colorMuted, strings.Repeat("─", width-(halves+1)/2)) + fmt.Sprintf("  %3d%%", int(fraction*100))
}
