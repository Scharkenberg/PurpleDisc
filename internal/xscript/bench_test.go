package xscript

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/text/transform"
)

// Optional tokens on both sides and a mismatch at the end: matching takes at most
// len(q) × len(r) steps, never a try of every way to skip them.
func TestMatchKeysBounded(t *testing.T) {
	q := strings.Repeat("K", 40) + "d"
	r := strings.Repeat("K", 40) + "t"
	start := time.Now()
	if MatchKeys(q, r) {
		t.Fatal("a mismatch at the end matched")
	}
	if d := time.Since(start); d > 100*time.Millisecond { // exponential tries would take seconds
		t.Fatalf("40 optional tokens a side took %v", d)
	}
	if !MatchKeys(strings.Repeat("K", 40)+"d", strings.Repeat("K", 40)+"d") {
		t.Fatal("the same key did not match")
	}
}

// The hang's shape at a size that ends before the fix: 9 optional tokens and a consonant
// against 18 optional tokens.
func BenchmarkMatchKeysOptional(b *testing.B) {
	q, r := strings.Repeat("K", 9)+"d", strings.Repeat("K", 18)
	b.ReportAllocs()
	for b.Loop() {
		MatchKeys(q, r)
	}
}

// "ido malka" against a five-word Hebrew title.
func BenchmarkMatchKeys(b *testing.B) {
	q, r := Key("ido malka"), Key("עידו מלכה שיר אהבה חדש")
	b.ReportAllocs()
	for b.Loop() {
		MatchKeys(q, r)
	}
}

// Key of a four-word Hebrew title.
func BenchmarkKey(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Key("עידו מלכה שיר חדש")
	}
}

// Every code point Fold lets past the normalizer comes out of it unchanged.
func TestFoldPlainIsUnchanged(t *testing.T) {
	tr := unaccent.Get().(transform.Transformer)
	defer unaccent.Put(tr)
	for r := rune(0x80); r < tableSize; r++ {
		if !plain()[r] {
			continue
		}
		s := "a" + string(r) + "b" + string(r)
		if out, _, err := transform.String(tr, s); err != nil || out != s {
			t.Errorf("U+%04X: %q became %q", r, s, out)
		}
		if !utf8.ValidRune(r) {
			t.Errorf("U+%04X is no rune", r)
		}
	}
}
