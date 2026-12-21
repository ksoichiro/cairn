package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/ksoichiro/cairn/internal/prism"
)

const (
	reverseOn = "\x1b[7m"
	boldOn    = "\x1b[1m"
	dimOn     = "\x1b[2m"
	redOn     = "\x1b[31m"
	reset     = "\x1b[0m"
)

const help = "↑↓ move  ⏎ launch  x stop  / name  m mc  l loader  f group  r running  s sort  v reverse  c clear  q quit"

// chrome is the number of lines that are not instance rows.
const chrome = 5

// view renders the whole screen as w x h cells, lines joined by "\n".
func (m *model) view(w, h int) string {
	if w < 20 {
		w = 20
	}
	if h < chrome+1 {
		h = chrome + 1
	}
	rows := h - chrome
	m.pageSize = rows

	lines := []string{
		boldOn + fit(m.title(), w) + reset,
		dimOn + fit(m.filterLine(), w) + reset,
	}

	cols := m.columns(w)
	lines = append(lines, dimOn+fit(cols.format("NAME", "GROUP", "MC", "LOADER", "MODS", "LAST LAUNCH", "STATE"), w)+reset)

	top := 0
	if m.cursor >= rows {
		top = m.cursor - rows + 1
	}
	for i := 0; i < rows; i++ {
		idx := top + i
		if idx >= len(m.visible) {
			if i == 0 {
				msg := "No instances match."
				if !m.loaded {
					msg = "Loading..."
				}
				lines = append(lines, fit(msg, w))
			} else {
				lines = append(lines, "")
			}
			continue
		}
		inst := m.visible[idx]
		line := fit(cols.format(inst.Name, orDash(inst.Group), orDash(inst.MinecraftVersion),
			loaderLabel(inst), fmt.Sprint(inst.ModCount), lastLaunchLabel(inst.LastLaunch), m.state(inst)), w)
		if idx == m.cursor {
			line = reverseOn + pad(line, w) + reset
		}
		lines = append(lines, line)
	}

	switch {
	case m.mode == modeName:
		lines = append(lines, fit("name: "+m.name+"█   (⏎ keep, esc cancel)", w))
	case m.mode == modeMC:
		lines = append(lines, fit("mc: "+m.mc+"█   (⏎ keep, esc cancel)", w))
	case m.statusErr:
		lines = append(lines, redOn+fit(m.status, w)+reset)
	default:
		lines = append(lines, fit(m.status, w))
	}
	lines = append(lines, dimOn+fit(help, w)+reset)
	return strings.Join(lines, "\n")
}

func (m *model) title() string {
	order := string(m.sortKey)
	if m.reverse {
		order += " (reversed)"
	}
	return fmt.Sprintf("cairn  %d/%d instances  sort: %s", len(m.visible), len(m.all), order)
}

func (m *model) filterLine() string {
	parts := []string{}
	if m.name != "" {
		parts = append(parts, "name="+m.name)
	}
	if m.loader != "" {
		parts = append(parts, "loader="+m.loader)
	}
	if m.mc != "" {
		parts = append(parts, "mc="+m.mc)
	}
	if m.group != "" {
		parts = append(parts, "group="+m.group)
	}
	if m.runningOnly {
		parts = append(parts, "running only")
	}
	if len(parts) == 0 {
		return "filter: none"
	}
	return "filter: " + strings.Join(parts, "  ")
}

func (m *model) state(inst prism.Instance) string {
	if b := m.busy[inst.ID]; b != "" {
		return b + "..."
	}
	if inst.Running {
		return "● running"
	}
	return ""
}

type columns [7]int

// columns sizes the table: natural widths, capped, and the name column gives
// way when the terminal is narrow.
func (m *model) columns(w int) columns {
	caps := columns{40, 16, 8, 20, 4, 16, 12}
	var c columns
	for i, h := range []string{"NAME", "GROUP", "MC", "LOADER", "MODS", "LAST LAUNCH", "STATE"} {
		c[i] = visibleLen(h)
	}
	for _, inst := range m.visible {
		for i, s := range []string{inst.Name, orDash(inst.Group), orDash(inst.MinecraftVersion),
			loaderLabel(inst), fmt.Sprint(inst.ModCount), lastLaunchLabel(inst.LastLaunch), m.state(inst)} {
			c[i] = max(c[i], visibleLen(s))
		}
	}
	for i := range c {
		c[i] = min(c[i], caps[i])
	}
	total := 2 * (len(c) - 1)
	for _, n := range c {
		total += n
	}
	if over := total - w; over > 0 {
		c[0] = max(8, c[0]-over)
	}
	return c
}

func (c columns) format(cells ...string) string {
	parts := make([]string, len(c))
	for i := range c {
		parts[i] = pad(fit(cells[i], c[i]), c[i])
	}
	return strings.TrimRight(strings.Join(parts, "  "), " ")
}

// fit shortens s to at most w cells, ending with "…" when it cuts.
func fit(s string, w int) string {
	if visibleLen(s) <= w {
		return s
	}
	limit := w - 1 // room for "…"
	if w <= 1 {
		limit = max(w, 0)
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		cw := cellWidth(r)
		if n+cw > limit {
			break
		}
		b.WriteRune(r)
		n += cw
	}
	if w > 1 {
		b.WriteString("…")
	}
	return b.String()
}

// pad right-pads s with spaces to w cells, ignoring escape sequences.
func pad(s string, w int) string {
	n := visibleLen(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

// visibleLen counts the terminal cells s occupies, skipping SGR escape
// sequences.
func visibleLen(s string) int {
	n, esc := 0, false
	for _, r := range s {
		switch {
		case esc:
			if r == 'm' {
				esc = false
			}
		case r == 0x1b:
			esc = true
		default:
			n += cellWidth(r)
		}
	}
	return n
}

// wideRanges lists the East Asian Wide and Fullwidth blocks (and the common
// emoji blocks) that terminals draw two cells wide. Ambiguous-width runes
// such as "…" and "●" stay one cell, as in the default macOS terminals.
var wideRanges = [][2]rune{
	{0x1100, 0x115F},   // Hangul Jamo initials
	{0x2E80, 0x303E},   // CJK radicals, symbols and punctuation
	{0x3041, 0x33FF},   // Hiragana, Katakana, CJK compatibility
	{0x3400, 0x4DBF},   // CJK Extension A
	{0x4E00, 0x9FFF},   // CJK Unified Ideographs
	{0xA000, 0xA4CF},   // Yi
	{0xA960, 0xA97F},   // Hangul Jamo Extended-A
	{0xAC00, 0xD7A3},   // Hangul syllables
	{0xF900, 0xFAFF},   // CJK compatibility ideographs
	{0xFE10, 0xFE19},   // vertical forms
	{0xFE30, 0xFE6F},   // CJK compatibility and small forms
	{0xFF00, 0xFF60},   // fullwidth forms
	{0xFFE0, 0xFFE6},   // fullwidth signs
	{0x1F300, 0x1F64F}, // pictographs, emoticons
	{0x1F900, 0x1F9FF}, // supplemental pictographs
	{0x20000, 0x2FFFD}, // CJK Extensions B-F
	{0x30000, 0x3FFFD}, // CJK Extension G and later
}

// cellWidth is the number of terminal cells r occupies.
func cellWidth(r rune) int {
	switch {
	case r == 0x200B || r == 0x200D || (r >= 0xFE00 && r <= 0xFE0F):
		return 0 // zero-width space/joiner, variation selectors
	case unicode.In(r, unicode.Mn, unicode.Me):
		return 0 // combining marks
	}
	for _, rg := range wideRanges {
		if r < rg[0] {
			break
		}
		if r <= rg[1] {
			return 2
		}
	}
	return 1
}

func loaderLabel(inst prism.Instance) string {
	if inst.Loader == prism.LoaderNone {
		return prism.LoaderVanilla
	}
	if inst.LoaderVersion == "" {
		return string(inst.Loader)
	}
	return string(inst.Loader) + " " + inst.LoaderVersion
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
