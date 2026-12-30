// Package translit spells lyrics written in other scripts in Latin letters, so a reader can
// follow a song they cannot read. Cyrillic, Greek, Hangul and kana are spelled here, the same
// on every platform; the other scripts (Chinese, Arabic, Hebrew, the Indic scripts, Thai and
// the rest) go to the system's ICU where there is one. Japanese lyrics keep their kanji, which
// ICU would read as Chinese.
package translit

import (
	"strings"
	"sync"
	"unicode"
)

// anyLatin is the ICU transform for the scripts spelled by the system: every script to Latin,
// then plain letters, except the pinyin tone vowels.
const anyLatin = "Any-Latin; [^āáǎàēéěèīíǐìōóǒòūúǔùǖǘǚǜüĀÁǍÀĒÉĚÈĪÍǏÌŌÓǑÒŪÚǓÙǕǗǙǛÜ] Latin-ASCII"

var backend struct {
	sync.RWMutex
	f func(text, id string) string
}

// SetBackend sets the system transform: f spells text by the ICU transform id and answers ""
// when it cannot. Platforms with a known ICU set it themselves; nil removes it.
func SetBackend(f func(text, id string) string) {
	backend.Lock()
	backend.f = f
	backend.Unlock()
}

func system(text string) string {
	backend.RLock()
	f := backend.f
	backend.RUnlock()
	if f == nil {
		return ""
	}
	return f(text, anyLatin)
}

// Lines is the Latin spelling of each line of one song, "" for a line already in Latin
// letters (or one nothing could spell); nil when no line has one. The song as a whole
// decides how Cyrillic is read (Ukrainian letters anywhere make it Ukrainian) and whether
// Han characters are Japanese kanji (any kana makes them so).
func Lines(lines []string) []string {
	var ctx context
	for _, l := range lines {
		for _, r := range l {
			switch {
			case isKana(r):
				ctx.japanese = true
			case strings.ContainsRune("іїєґІЇЄҐ", r):
				ctx.ukrainian = true
			}
		}
	}
	var out []string
	for i, l := range lines {
		if s := ctx.line(l); s != "" {
			if out == nil {
				out = make([]string, len(lines))
			}
			out[i] = s
		}
	}
	return out
}

type context struct{ japanese, ukrainian bool }

type kind int

const (
	kCopy kind = iota
	kCyrillic
	kGreek
	kHangul
	kKana
	kHan
	kOther
)

func kindOf(r rune) kind {
	switch {
	case r < 0x80, unicode.Is(unicode.Latin, r):
		return kCopy
	case unicode.Is(unicode.Cyrillic, r):
		return kCyrillic
	case unicode.Is(unicode.Greek, r):
		return kGreek
	case r >= 0xAC00 && r <= 0xD7A3:
		return kHangul
	case isKana(r):
		return kKana
	case unicode.Is(unicode.Han, r):
		return kHan
	case unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r):
		if unicode.Is(unicode.Inherited, r) {
			return -1 // a mark: belongs to the run before it
		}
		return kOther
	}
	return kCopy
}

func isKana(r rune) bool {
	return r >= 0x3041 && r <= 0x309F || r >= 0x30A0 && r <= 0x30FF || r >= 0x31F0 && r <= 0x31FF
}

// line is one line's Latin spelling, "" when it has no letters of another script.
func (c context) line(s string) string {
	var b strings.Builder
	any := false
	prev := kCopy
	runs := splitRuns(s)
	for _, run := range runs {
		var piece string
		switch run.k {
		case kCopy:
			piece = run.s
		case kCyrillic:
			piece = cyrillic(run.s, c.ukrainian)
		case kGreek:
			piece = greek(run.s)
		case kHangul:
			piece = hangul(run.s)
		case kKana:
			piece = kana(run.s)
		case kHan:
			if !c.japanese {
				piece = system(run.s)
			}
		case kOther:
			piece = system(run.s)
		}
		if run.k != kCopy {
			any = true
			if piece == "" {
				piece = run.s
			}
		}
		// Chinese and Japanese leave no spaces between words: keep the spelled Han apart
		// from what is next to it.
		if b.Len() > 0 && (run.k == kHan || prev == kHan) && run.k != prev && !endsSpace(b.String()) && !startsSpace(piece) {
			b.WriteByte(' ')
		}
		b.WriteString(piece)
		prev = run.k
	}
	if !any {
		return ""
	}
	out := tidy(b.String())
	if out == strings.TrimSpace(s) {
		return ""
	}
	return out
}

type run struct {
	k kind
	s string
}

// splitRuns cuts s where the kind of letter changes; spaces inside a run of one script stay
// in it, so ICU sees whole phrases.
func splitRuns(s string) []run {
	var runs []run
	start, cur := 0, kCopy
	for i, r := range s {
		k := kindOf(r)
		if k < 0 || r == ' ' && cur != kCopy {
			continue
		}
		if k != cur {
			if i > start {
				runs = append(runs, run{cur, s[start:i]})
			}
			start, cur = i, k
		}
	}
	if start < len(s) {
		runs = append(runs, run{cur, s[start:]})
	}
	// A run that ended on spaces gives them back to the plain text after it.
	for i := range runs {
		if runs[i].k == kCopy {
			continue
		}
		t := strings.TrimRight(runs[i].s, " ")
		if n := len(runs[i].s) - len(t); n > 0 {
			runs[i].s = t
			if i+1 < len(runs) && runs[i+1].k == kCopy {
				runs[i+1].s = strings.Repeat(" ", n) + runs[i+1].s
			} else {
				runs = append(runs[:i+1], append([]run{{kCopy, strings.Repeat(" ", n)}}, runs[i+1:]...)...)
			}
		}
	}
	return runs
}

func endsSpace(s string) bool   { return s != "" && s[len(s)-1] == ' ' }
func startsSpace(s string) bool { return s != "" && s[0] == ' ' }

// punct is East Asian punctuation in its Latin form.
var punct = strings.NewReplacer("。", ". ", "、", ", ", "「", "\"", "」", "\"", "『", "\"", "』", "\"", "・", " ", "〜", "~", "　", " ", "…", "...", "《", "\"", "》", "\"", "【", "[", "】", "]")

// tidy turns East Asian punctuation and full-width letters into their Latin forms and
// collapses runs of spaces.
func tidy(s string) string {
	s = punct.Replace(s)
	s = strings.Map(func(r rune) rune {
		if r >= 0xFF01 && r <= 0xFF5E {
			return r - 0xFEE0
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, " .", ".")
	s = strings.ReplaceAll(s, " ,", ",")
	return s
}

// withCase gives lat the case of the letter it spells: all capitals inside a capitalized
// word, an initial capital otherwise.
func withCase(lat string, upper, wordUpper bool) string {
	if !upper || lat == "" {
		return lat
	}
	if wordUpper {
		return strings.ToUpper(lat)
	}
	r := []rune(lat)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// spell spells s letter by letter through table (keyed by lower-case letters); letters not
// in it stay.
func spell(s string, table func(r rune, next rune) string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		lo := unicode.ToLower(r)
		next := rune(0)
		if i+1 < len(rs) {
			next = unicode.ToLower(rs[i+1])
		}
		lat := table(lo, next)
		if lat == "\x00" {
			b.WriteRune(r)
			continue
		}
		up := unicode.IsUpper(r)
		wordUp := up && i+1 < len(rs) && unicode.IsUpper(rs[i+1]) || up && i > 0 && unicode.IsUpper(rs[i-1]) && (i+1 == len(rs) || !unicode.IsLetter(rs[i+1]))
		b.WriteString(withCase(lat, up, wordUp))
	}
	return b.String()
}

var russian = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo", 'ж': "zh", 'з': "z",
	'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r",
	'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh",
	'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "'", 'э': "e", 'ю': "yu", 'я': "ya",
	// Belarusian, Serbian, Macedonian
	'ў': "w", 'і': "i", 'ђ': "đ", 'ј': "j", 'љ': "lj", 'њ': "nj", 'ћ': "ć", 'џ': "dž", 'ѓ': "gj",
	'ќ': "kj", 'ѕ': "dz",
}

var ukrainian = map[rune]string{
	'г': "h", 'ґ': "g", 'е': "e", 'є': "ye", 'и': "y", 'і': "i", 'ї': "yi", 'й': "y", 'щ': "shch",
	'ь': "'",
}

func cyrillic(s string, ukr bool) string {
	return spell(s, func(r, _ rune) string {
		if ukr {
			if l, ok := ukrainian[r]; ok {
				return l
			}
		}
		if l, ok := russian[r]; ok {
			return l
		}
		return "\x00"
	})
}

var greekLetters = map[rune]string{
	'α': "a", 'β': "v", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "i", 'θ': "th", 'ι': "i",
	'κ': "k", 'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "x", 'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s",
	'ς': "s", 'τ': "t", 'υ': "y", 'φ': "f", 'χ': "ch", 'ψ': "ps", 'ω': "o",
	'ά': "a", 'έ': "e", 'ή': "i", 'ί': "i", 'ό': "o", 'ύ': "y", 'ώ': "o", 'ϊ': "i", 'ϋ': "y",
	'ΐ': "i", 'ΰ': "y",
}

func greek(s string) string {
	// The vowel pairs read as one sound first.
	for _, p := range [][2]string{{"ου", "ou"}, {"ού", "ou"}, {"αυ", "av"}, {"αύ", "av"}, {"ευ", "ev"}, {"εύ", "ev"}, {"Ου", "Ou"}, {"Ού", "Ou"}, {"ΟΥ", "OU"}, {"Αυ", "Av"}, {"Ευ", "Ev"}} {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	return spell(s, func(r, _ rune) string {
		if l, ok := greekLetters[r]; ok {
			return l
		}
		return "\x00"
	})
}
