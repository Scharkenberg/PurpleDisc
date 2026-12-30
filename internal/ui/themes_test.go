package ui

import (
	"testing"
)

// Secondary text reads on a dark terminal (black up to #303030) and on the selected
// row; the header chips' text reads on the accent.
func TestPaletteContrast(t *testing.T) {
	for _, p := range palettes {
		for _, bg := range []hexCol{"#000000", "#1E1E1E", "#303030", p.sel} {
			if c := contrast(p.dim, bg); c < 4.5 {
				t.Errorf("%s: dim %s on %s is %.2f:1, want 4.5", p.name, p.dim, bg, c)
			}
		}
		if c := contrast(p.onAccent, p.accent); c < 4.5 {
			t.Errorf("%s: %s on the accent %s is %.2f:1, want 4.5", p.name, p.onAccent, p.accent, c)
		}
	}
}

// On a light terminal the light variant keeps dim text and the status readable on white and on
// its selection and surface colours, and the keycaps' dark text on the surface; on a dark one
// the keycaps' light text reads on each palette's surface.
func TestLightPaletteAndSurfacesContrast(t *testing.T) {
	for _, d := range palettes {
		p := lightOf(d)
		for _, bg := range []hexCol{"#FFFFFF", "#F5F5F5", p.sel, p.surface} {
			if c := contrast(p.dim, bg); c < 4.5 {
				t.Errorf("%s light: dim %s on %s is %.2f:1", p.name, p.dim, bg, c)
			}
		}
		if c := contrast(p.status, "#FFFFFF"); c < 4.5 {
			t.Errorf("%s light: status %s on white is %.2f:1", p.name, p.status, c)
		}
		if c := contrast("#1A1A1A", p.surface); c < 4.5 {
			t.Errorf("%s light: keycap text on %s is %.2f:1", p.name, p.surface, c)
		}
		if c := contrast("#F0F0F0", d.surface); c < 4.5 {
			t.Errorf("%s: keycap text on %s is %.2f:1", d.name, d.surface, c)
		}
		// Titles, marks and the play glyph in the accent: darkened until they read on white.
		if c := contrast(readableOn(d.accent, "#FFFFFF"), "#FFFFFF"); c < 4.5 {
			t.Errorf("%s light: accent text on white is %.2f:1", p.name, c)
		}
		// The selected row and the badges: the theme's text on its selection.
		if c := contrast("#1A1A1A", p.sel); c < 4.5 {
			t.Errorf("%s light: selected text on %s is %.2f:1", p.name, p.sel, c)
		}
		if c := contrast("#F0F0F0", d.sel); c < 4.5 {
			t.Errorf("%s: selected text on %s is %.2f:1", d.name, d.sel, c)
		}
	}
}
