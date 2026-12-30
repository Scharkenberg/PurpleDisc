// Package xscript matches names across Latin, Hebrew, Arabic, Cyrillic and Greek writing: Key
// reduces a name to the sounds its consonants spell, so "ido malka" and "עידו מלכה" meet, and
// Guess writes a query in another script for a search. The tables are hand-written; Key's
// classes are what its test table needs and no more.
package xscript

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Script is a writing system Key and Guess know.
type Script uint8

const (
	None Script = iota // no letters, or letters of no script below
	Latin
	Hebrew
	Arabic
	Cyrillic
	Greek
)

// Scripts is every script with a table, in the order searches try them.
var Scripts = []Script{Latin, Hebrew, Arabic, Cyrillic, Greek}

// scripts is scriptOf of the first 8 192 code points (every Latin, Hebrew, Arabic, Cyrillic and
// Greek letter a name uses but the extended blocks), read from a table: one lookup a letter.
var scripts = sync.OnceValue(func() *[tableSize]Script {
	var s [tableSize]Script
	for r := range s {
		s[r] = scriptOfSlow(rune(r))
	}
	return &s
})

// tableSize is how many code points the lookup tables hold.
const tableSize = 0x2000

func scriptOf(r rune) Script {
	if r >= 0 && r < tableSize {
		return scripts()[r]
	}
	return scriptOfSlow(r)
}

func scriptOfSlow(r rune) Script {
	switch {
	case r < 0x80 || unicode.Is(unicode.Latin, r):
		if unicode.IsLetter(r) {
			return Latin
		}
	case unicode.Is(unicode.Hebrew, r):
		return Hebrew
	case unicode.Is(unicode.Arabic, r):
		return Arabic
	case unicode.Is(unicode.Cyrillic, r):
		return Cyrillic
	case unicode.Is(unicode.Greek, r):
		return Greek
	}
	return None
}

// Of is the script most of s's letters are in; None when s has none of them.
func Of(s string) Script {
	var n [6]int
	for _, r := range s {
		n[scriptOf(r)]++
	}
	best := None
	for sc := Latin; sc <= Greek; sc++ {
		if n[sc] > n[best] || best == None && n[sc] > 0 {
			best = sc
		}
	}
	return best
}

// Has reports whether s has a letter outside sc (among the scripts with a table).
func Has(s string, sc Script) bool {
	for _, r := range s {
		if x := scriptOf(r); x != None && x != sc {
			return true
		}
	}
	return false
}

// Mask is the scripts with a table s has letters of, one bit each (1 << Script).
func Mask(s string) uint8 {
	var m uint8
	for _, r := range s {
		if x := scriptOf(r); x != None {
			m |= 1 << x
		}
	}
	return m
}

// unaccent drops accents; a chain is reused, as one costs about 10 KB to make.
var unaccent = sync.Pool{New: func() any { return transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC) }}

// plain marks the code points unaccent leaves as they are: in their decomposed form already, not
// a mark, not a Hangul jamo (which composes). A text of those (Hebrew or Arabic letters without
// points, most Cyrillic) skips the normalizer.
var plain = sync.OnceValue(func() *[tableSize]bool {
	var p [tableSize]bool
	for r := range p {
		c := rune(r)
		p[r] = utf8.ValidRune(c) && !unicode.In(c, unicode.M) && (c < 0x1100 || c >= 0x1200) && norm.NFD.IsNormalString(string(c))
	}
	return &p
})

// Fold is s without case and accents (and Hebrew and Arabic vowel points), for matching.
func Fold(s string) string {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r < tableSize && plain()[r] {
			i += n
			continue
		}
		t := unaccent.Get().(transform.Transformer)
		if out, _, err := transform.String(t, s); err == nil {
			s = out
		}
		unaccent.Put(t)
		break
	}
	return strings.ToLower(s)
}

// A key is words of tokens, one ASCII byte each but for a letter of no table, which stands for itself:
//   - a lower-case letter is a consonant class: b (b v), k (k q, hard c, ck), p (p f ph), c (ts tz),
//     s (s sh), t (t th), d, g, j, l, m, n, r, z; x is Latin z, which is z or ts;
//   - an upper-case letter is a class a letter may also leave silent: K (h, ch, kh, ח כ ח خ ح х χ),
//     B (Hebrew and Arabic ו و inside a word, Latin w), M and N (Greek μπ ντ γκ: mb, nd, ng);
//   - a digit is a word's last vowel: 1 a, 2 i, 3 o as Latin writes it (it must be met), 4 a, 5 i,
//     6 o as another script writes it, 7 any vowel (Latin e, Hebrew ה א ע, Arabic ه ع): those
//     may be met or not.
// Vowels inside a word are dropped. A doubled consonant folds only where its letters touch in a
// script that writes its vowels (Latin, Cyrillic, Greek): mama keeps both m.

func latinCons(r rune) (rune, bool) {
	switch r {
	case 'b', 'v':
		return 'b', true
	case 'f', 'p':
		return 'p', true
	case 'q', 'k':
		return 'k', true
	case 'ß', 's':
		return 's', true
	case 'h':
		return 'K', true
	case 'w':
		return 'B', true
	case 'z':
		return zLatin, true
	case 'd', 'g', 'j', 'l', 'm', 'n', 'r', 't':
		return r, true
	}
	return 0, false
}

// zLatin is Latin z's token, which meets z or ts (c).
const zLatin = 'x'

func hebrewCons(r rune) (rune, bool) {
	switch r {
	case 'ב':
		return 'b', true
	case 'ג':
		return 'g', true
	case 'ד':
		return 'd', true
	case 'ז':
		return 'z', true
	case 'ח', 'כ', 'ך':
		return 'K', true
	case 'ט', 'ת':
		return 't', true
	case 'ל':
		return 'l', true
	case 'מ', 'ם':
		return 'm', true
	case 'נ', 'ן':
		return 'n', true
	case 'ס', 'ש':
		return 's', true
	case 'פ', 'ף':
		return 'p', true
	case 'צ', 'ץ':
		return 'c', true
	case 'ק':
		return 'k', true
	case 'ר':
		return 'r', true
	}
	return 0, false
}

func arabicCons(r rune) (rune, bool) {
	switch r {
	case 'ب':
		return 'b', true
	case 'پ', 'ف':
		return 'p', true
	case 'ت', 'ث', 'ط':
		return 't', true
	case 'ج':
		return 'j', true
	case 'چ', 'ق', 'ك', 'ک':
		return 'k', true
	case 'ح', 'خ':
		return 'K', true
	case 'د', 'ذ', 'ض':
		return 'd', true
	case 'ر':
		return 'r', true
	case 'ز', 'ژ', 'ظ':
		return 'z', true
	case 'س', 'ش', 'ص':
		return 's', true
	case 'غ', 'گ':
		return 'g', true
	case 'ل':
		return 'l', true
	case 'م':
		return 'm', true
	case 'ن':
		return 'n', true
	}
	return 0, false
}

func cyrillicCons(r rune) (rune, bool) {
	switch r {
	case 'б', 'в':
		return 'b', true
	case 'г', 'ґ':
		return 'g', true
	case 'д':
		return 'd', true
	case 'ж', 'з':
		return 'z', true
	case 'к', 'ч':
		return 'k', true
	case 'л':
		return 'l', true
	case 'м':
		return 'm', true
	case 'н':
		return 'n', true
	case 'п', 'ф':
		return 'p', true
	case 'р':
		return 'r', true
	case 'с', 'ш', 'щ':
		return 's', true
	case 'т':
		return 't', true
	case 'х':
		return 'K', true
	case 'ц':
		return 'c', true
	}
	return 0, false
}

func greekCons(r rune) (rune, bool) {
	switch r {
	case 'β':
		return 'b', true
	case 'γ':
		return 'g', true
	case 'δ':
		return 'd', true
	case 'ζ':
		return 'z', true
	case 'θ', 'τ':
		return 't', true
	case 'κ':
		return 'k', true
	case 'λ':
		return 'l', true
	case 'μ':
		return 'm', true
	case 'ν':
		return 'n', true
	case 'π', 'φ':
		return 'p', true
	case 'ρ':
		return 'r', true
	case 'σ', 'ς':
		return 's', true
	case 'χ':
		return 'K', true
	}
	return 0, false
}

// lastVowel is a Cyrillic or Greek vowel's kind when it is a word's last (as another script writes it).
func lastVowel(r rune) (rune, bool) {
	switch r {
	case 'а', 'я', 'α':
		return '4', true
	case 'и', 'ы', 'й', 'і', 'ї', 'η', 'ι', 'υ':
		return '5', true
	case 'о', 'у', 'ю', 'ё', 'ο', 'ω':
		return '6', true
	case 'е', 'э', 'є', 'ε':
		return '7', true
	}
	return 0, false
}

// either is a when on, else b.
func either(on bool, a, b rune) rune {
	if on {
		return a
	}
	return b
}

// word is one word's tokens, appended to the key being made.
type word struct {
	out  []byte
	prev rune // the last token, while it may fold with the next
}

func (w *word) add(t rune, folds bool) {
	if folds && t == w.prev {
		return
	}
	w.out = utf8.AppendRune(w.out, t)
	w.prev = 0
	if folds {
		w.prev = t
	}
}

// Key is s reduced, word by word, to the tokens above: "ido malka" and "עידו מלכה" meet.
func Key(s string) string { return KeyFolded(Fold(s)) }

// KeyFolded is Key of s already folded (Fold): a filter that folded its text makes its key from it.
func KeyFolded(s string) string {
	out := make([]byte, 0, len(s))
	var buf [48]rune
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsLetter(r) {
			i += n
			continue
		}
		rs := buf[:0]
		for i < len(s) {
			r, n = utf8.DecodeRuneInString(s[i:])
			if !unicode.IsLetter(r) {
				break
			}
			rs = append(rs, r)
			i += n
		}
		start := len(out)
		if start > 0 {
			out = append(out, ' ')
		}
		if out = keyWord(rs, out); len(out) == start+1 && start > 0 {
			out = out[:start] // a word of no tokens
		}
	}
	return string(out)
}

func keyWord(rs []rune, out []byte) []byte {
	w := word{out: out}
	// last reports whether i is the word's last letter, ignoring a final hamza or soft sign.
	last := func(i int) bool {
		for j := i + 1; j < len(rs); j++ {
			if !strings.ContainsRune("ءьъ", rs[j]) {
				return false
			}
		}
		return true
	}
	at := func(i int) rune {
		if i < len(rs) {
			return rs[i]
		}
		return 0
	}
	for i := 0; i < len(rs); i++ {
		r, n := rs[i], at(i+1)
		switch scriptOf(r) {
		case Latin:
			switch {
			case strings.ContainsRune("aeiouy", r):
				if last(i) {
					var v rune
					switch r {
					case 'a':
						v = '1'
					case 'i', 'y':
						v = '2'
					case 'o', 'u':
						v = '3'
					case 'e':
						v = '7'
					}
					w.add(v, false)
				} else {
					w.prev = 0
				}
			case r == 't' && n == 'c' && at(i+2) == 'h':
				i += 2
				w.add('K', false)
			case r == 'c' && n == 'h', r == 'k' && n == 'h':
				i++
				w.add('K', false)
			case r == 'c' && n == 'k':
				i++
				w.add('k', true)
			case r == 'c':
				if n == 'e' || n == 'i' || n == 'y' {
					w.add('s', true)
				} else {
					w.add('k', true)
				}
			case r == 't' && (n == 's' || n == 'z'):
				i++
				w.add('c', true)
			case (r == 's' || r == 'p' || r == 't' || r == 'g' || r == 'z') && n == 'h':
				i++
				w.add(r, true) // sh, ph, th, gh, zh: the letter's own class
			case r == 'x':
				w.add('k', true)
				w.add('s', true)
			default:
				if t, ok := latinCons(r); ok {
					w.add(t, t >= 'a')
				} else {
					w.add(r, false)
				}
			}
		case Hebrew:
			switch r {
			case 'א', 'ע':
				if last(i) {
					w.add('7', false)
				}
			case 'ה':
				w.add(either(last(i), '7', 'K'), false)
			case 'י':
				if last(i) {
					w.add('5', false)
				}
			case 'ו':
				switch {
				case i == 0:
					w.add('b', false)
				case last(i):
					w.add('6', false)
				default:
					w.add('B', false)
				}
			default:
				if t, ok := hebrewCons(r); ok {
					w.add(t, false)
				}
			}
		case Arabic:
			switch r {
			case 'ا', 'ى', 'ة':
				if last(i) {
					w.add('4', false)
				}
			case 'ي', 'ی':
				if last(i) {
					w.add('5', false)
				}
			case 'و':
				w.add(either(last(i), '6', 'B'), false)
			case 'ه':
				w.add(either(last(i), '7', 'K'), false)
			case 'ع':
				if last(i) {
					w.add('7', false)
				}
			default:
				if t, ok := arabicCons(r); ok {
					w.add(t, false)
				}
			}
		case Cyrillic:
			if v, ok := lastVowel(r); ok {
				if last(i) {
					w.add(v, false)
				} else {
					w.prev = 0
				}
			} else if t, ok := cyrillicCons(r); ok {
				w.add(t, t >= 'a')
			}
		case Greek:
			switch {
			case r == 'ο' && n == 'υ':
				i++
				if last(i) {
					w.add('6', false)
				} else {
					w.prev = 0
				}
			case r == 'μ' && n == 'π':
				i++
				w.add('M', false)
				w.add('b', true)
			case r == 'ν' && n == 'τ':
				i++
				w.add('N', false)
				w.add('d', true)
			case r == 'γ' && (n == 'κ' || n == 'γ'):
				i++
				w.add('N', false)
				w.add('g', true)
			case r == 'τ' && n == 'σ':
				i++
				w.add('c', true)
			case r == 'τ' && n == 'ζ':
				i++
				w.add('z', true)
			case r == 'ξ':
				w.add('k', true)
				w.add('s', true)
			case r == 'ψ':
				w.add('p', true)
				w.add('s', true)
			default:
				if v, ok := lastVowel(r); ok {
					if last(i) {
						w.add(v, false)
					} else {
						w.prev = 0
					}
				} else if t, ok := greekCons(r); ok {
					w.add(t, t >= 'a')
				}
			}
		default:
			w.add(r, false) // a letter of no table stands for itself
		}
	}
	return w.out
}

func isVowel(t byte) bool  { return t >= '1' && t <= '7' }
func optional(t byte) bool { return t >= '4' && t <= '7' || t >= 'A' && t <= 'Z' }

// vowelKind is a, i or o for a vowel token that says which, 0 for one that does not (7).
func vowelKind(t byte) byte {
	switch t {
	case '1', '4':
		return 'a'
	case '2', '5':
		return 'i'
	case '3', '6':
		return 'o'
	}
	return 0
}

// lowerTok is a token without its optional mark (K is k); a byte of a letter of no table is itself.
func lowerTok(t byte) byte {
	if t >= 'A' && t <= 'Z' {
		return t + 'a' - 'A'
	}
	return t
}

// sameSound reports whether two tokens stand for the same sound.
func sameSound(a, b byte) bool {
	if isVowel(a) || isVowel(b) {
		if !isVowel(a) || !isVowel(b) {
			return false
		}
		ka, kb := vowelKind(a), vowelKind(b)
		return ka == 0 || kb == 0 || ka == kb
	}
	a, b = lowerTok(a), lowerTok(b)
	if a == zLatin {
		a, b = b, a
	}
	if b == zLatin {
		return a == zLatin || a == 'z' || a == 'c'
	}
	return a == b
}

// begins reports whether query word q begins row word r (all of r when whole), an optional token
// on either side met or not. It fills a table of whether q[i:] begins r[j:] from the ends, two
// rows at a time: len(q) x len(r) steps, nothing allocated for words up to 64 tokens.
func begins(q, r string, whole bool) bool {
	var bufA, bufB [65]bool
	next, cur := bufA[:], bufB[:]
	if len(r) >= len(bufA) {
		next, cur = make([]bool, len(r)+1), make([]bool, len(r)+1)
	}
	next, cur = next[:len(r)+1], cur[:len(r)+1]
	// The query ended: met when the row may end too (not whole) or the rest of it may be silent.
	rest := true
	next[len(r)] = true
	for j := len(r) - 1; j >= 0; j-- {
		rest = rest && (isVowel(r[j]) || optional(r[j]))
		next[j] = !whole || rest
	}
	for i := len(q) - 1; i >= 0; i-- {
		qi := q[i]
		cur[len(r)] = optional(qi) && next[len(r)]
		for j := len(r) - 1; j >= 0; j-- {
			cur[j] = optional(qi) && next[j] || optional(r[j]) && cur[j+1] || sameSound(qi, r[j]) && next[j+1]
		}
		next, cur = cur, next
	}
	return next[0]
}

// MatchKeys reports whether every word of the query's key q begins a word of the row's key r. A
// query of one consonant alone matches only a word of that consonant alone.
func MatchKeys(q, r string) bool {
	if q == "" || r == "" {
		return false
	}
	consonants := 0
	for i := 0; i < len(q); i++ {
		if c := q[i]; c != ' ' && c&0xC0 != 0x80 && !isVowel(c) {
			consonants++ // a byte that starts a token
		}
	}
	for qw, qrest := cut(q); qw != ""; qw, qrest = cut(qrest) {
		found := false
		for rw, rrest := cut(r); rw != ""; rw, rrest = cut(rrest) {
			if begins(qw, rw, consonants == 1) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// cut is s's first word and the rest after it (words split by single spaces, as Key joins them).
func cut(s string) (word, rest string) {
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}
