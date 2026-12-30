package ui

import (
	"fmt"
	"math"

	"charm.land/lipgloss/v2"
)

// palette is a named color scheme for the TUI. dim and onAccent keep a WCAG contrast of
// at least 4.5:1 on a dark terminal and on the accent (TestPaletteContrast).
type palette struct {
	name     string
	accent   hexCol // titles, progress fill, now-playing, spinner
	dim      hexCol // secondary text
	empty    hexCol // progress remainder
	status   hexCol // status line
	sel      hexCol // selected row background
	onAccent hexCol // text on the accent (header chips)
	border   hexCol // the edges of panels out of focus (the focused one takes the accent)
	surface  hexCol // keycaps, toasts and questions
}

// palettes are cycled from Settings; the first is the default.
var palettes = []palette{
	{"deezer", "#A238FF", "#A0A0A0", "#4A4A4A", "#FFD700", "#3A1F5C", "#FFFFFF", "#5A4A6E", "#2E2540"},
	{"ocean", "#00AFFF", "#A0A0A0", "#3A3A3A", "#00FFFF", "#0F3550", "#111111", "#3A5568", "#16293A"},
	{"sunset", "#FF8700", "#A0A0A0", "#3A3A3A", "#FFAF00", "#4A2A10", "#111111", "#6A4A30", "#33241A"},
	{"mono", "#D0D0D0", "#A8A8A8", "#444444", "#BCBCBC", "#3A3A3A", "#111111", "#5A5A5A", "#2A2A2A"},
	{"matrix", "#00FF00", "#8FBF8F", "#303030", "#5FFF00", "#103A10", "#111111", "#3A6A3A", "#142A14"},
}

// lightOf is p for a light terminal background: the accent kept, text and surfaces dark on
// light (Bubble Tea reports the background; see the BackgroundColorMsg in update).
func lightOf(p palette) palette {
	p.dim, p.empty, p.status = "#5C5C5C", "#C4C4C4", "#7A4E00"
	a := rgbOf(p.accent) // the selection: the palette's accent, faint on white
	p.sel = hexCol(fmt.Sprintf("#%02X%02X%02X", mix(255, a[0], 0.16), mix(255, a[1], 0.16), mix(255, a[2], 0.16)))
	p.border, p.surface = "#B4B4B4", "#E8E8E8"
	return p
}

// contrast is the WCAG contrast ratio of two #RRGGBB colors.
func contrast(a, b hexCol) float64 {
	lum := func(c hexCol) float64 {
		var r, g, bl int
		_, _ = fmt.Sscanf(string(c), "#%02x%02x%02x", &r, &g, &bl)
		ch := func(v int) float64 {
			s := float64(v) / 255
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(bl)
	}
	la, lb := lum(a), lum(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// readableOn is c darkened step by step until it reads on bg at 4.5:1 (c itself when it does).
func readableOn(c, bg hexCol) hexCol {
	v := rgbOf(c)
	for range 40 {
		if contrast(c, bg) >= 4.5 {
			break
		}
		for i := range v {
			v[i] = v[i] * 9 / 10
		}
		c = hexCol(fmt.Sprintf("#%02X%02X%02X", v[0], v[1], v[2]))
	}
	return c
}

// applyTheme restyles the shared style vars and the spinner for palette i.
func (m *Model) applyTheme(i int) {
	if i < 0 || i >= len(palettes) {
		i = 0
	}
	m.theme = i
	p := palettes[i]
	if m.lightBg {
		p = lightOf(p)
	}

	accentColor, onAccent = p.accent, p.onAccent // fills keep the palette's own accent
	textAccent := p.accent
	if m.lightBg { // text in the accent on white: darkened to read (mono is 1.5:1 as it is)
		textAccent = readableOn(p.accent, "#FFFFFF")
	}
	accent = lipgloss.NewStyle().Foreground(textAccent).Bold(true)
	dim = lipgloss.NewStyle().Foreground(p.dim)
	latinLine = dim.Italic(true)
	barEmpty = lipgloss.NewStyle().Foreground(p.empty)
	barEmptyCol = p.empty
	statusSty = lipgloss.NewStyle().Foreground(p.status)
	selBg = p.sel
	borderSty = lipgloss.NewStyle().Foreground(p.border)
	focusSty = lipgloss.NewStyle().Foreground(textAccent)
	selFg = "#F0F0F0"
	if m.lightBg {
		selFg = "#1A1A1A"
	}
	surfaceSty = lipgloss.NewStyle().Background(p.surface).Foreground(selFg)
	m.spinner.Style = lipgloss.NewStyle().Foreground(p.accent)
}

// applyThemeByName applies a saved theme name (no-op fallback to default).
func (m *Model) applyThemeByName(name string) {
	for i, p := range palettes {
		if p.name == name {
			m.applyTheme(i)
			return
		}
	}
	m.applyTheme(0)
}

// cycleTheme advances to the next palette and persists it.
func (m *Model) cycleTheme() {
	next := (m.theme + 1) % len(palettes)
	m.applyTheme(next)
	_ = SaveTheme(palettes[next].name)
}

// hexCol is a color as "#rrggbb" ("" none): compared and stored as text, and a color.Color for
// Lip Gloss, whose Color is a function since v2.
type hexCol string

// RGBA is the color's value, as Lip Gloss reads it.
func (h hexCol) RGBA() (r, g, b, a uint32) { return lipgloss.Color(string(h)).RGBA() }
