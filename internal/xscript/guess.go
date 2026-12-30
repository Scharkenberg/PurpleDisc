package xscript

import (
	"strings"
	"unicode"
)

// Guess writes q in script to: one spelling, the commonest reading. A Latin q goes into Hebrew
// (with final forms), Arabic, Cyrillic or Greek; a q in one of those goes into Latin. "" when
// there is nothing to write (q already in to, or to has no table from q's script).
func Guess(q string, to Script) string {
	from := Of(q)
	if from == to || from == None {
		return ""
	}
	q = Fold(q)
	if from == Latin {
		return toScript(q, to)
	}
	if to != Latin {
		return ""
	}
	var b strings.Builder
	rs := []rune(q)
	for i, r := range rs {
		start := i == 0 || !unicode.IsLetter(rs[i-1])
		end := i+1 == len(rs) || !unicode.IsLetter(rs[i+1])
		next := rune(0)
		if !end {
			next = rs[i+1]
		}
		if s, ok := latinOf(r, next, start, end); ok {
			b.WriteString(s)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// latinOf is a letter of another script in Latin.
func latinOf(r, next rune, start, end bool) (string, bool) {
	switch r {
	// Hebrew: א and ע a vowel's seat (before ו or י the vowel is theirs), ו and י vowels inside
	// a word, ה a final a
	case 'א', 'ע':
		if start && next != 'ו' && next != 'י' {
			return "a", true
		}
		return "", true
	case 'ה':
		if end {
			return "a", true
		}
		return "h", true
	case 'ו':
		if start {
			return "v", true
		}
		return "o", true
	case 'י':
		if start && next != 0 && next != 'ו' && next != 'י' {
			return "y", true
		}
		return "i", true
	// Arabic: و and ي vowels inside a word, ة a final a
	case 'و':
		if start {
			return "w", true
		}
		return "u", true
	case 'ي', 'ى', 'ی':
		if start {
			return "y", true
		}
		return "i", true
	}
	s, ok := toLatin[r]
	return s, ok
}

var toLatin = map[rune]string{
	'ב': "b", 'ג': "g", 'ד': "d", 'ז': "z", 'ח': "ch", 'ט': "t", 'כ': "k", 'ך': "ch", 'ל': "l",
	'מ': "m", 'ם': "m", 'נ': "n", 'ן': "n", 'ס': "s", 'פ': "p", 'ף': "f", 'צ': "tz", 'ץ': "tz",
	'ק': "k", 'ר': "r", 'ש': "sh", 'ת': "t",

	'ا': "a", 'أ': "a", 'إ': "i", 'آ': "a", 'ء': "", 'ئ': "", 'ؤ': "", 'ة': "a", 'ه': "h", 'ع': "a",
	'ح': "h", 'ب': "b", 'پ': "p", 'ت': "t", 'ث': "th", 'ج': "j", 'چ': "ch", 'خ': "kh", 'د': "d",
	'ذ': "dh", 'ر': "r", 'ز': "z", 'ژ': "zh", 'س': "s", 'ش': "sh", 'ص': "s", 'ض': "d", 'ط': "t",
	'ظ': "z", 'غ': "gh", 'ف': "f", 'ق': "q", 'ك': "k", 'ک': "k", 'گ': "g", 'ل': "l", 'م': "m", 'ن': "n",

	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'ґ': "g", 'д': "d", 'е': "e", 'ё': "yo", 'є': "ye",
	'ж': "zh", 'з': "z", 'и': "i", 'і': "i", 'ї': "yi", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh",
	'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",

	'α': "a", 'β': "v", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "i", 'θ': "th", 'ι': "i",
	'κ': "k", 'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "x", 'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s",
	'ς': "s", 'τ': "t", 'υ': "y", 'φ': "f", 'χ': "ch", 'ψ': "ps", 'ω': "o",
}

// fromLatin is each script's letters for Latin, digraphs first; a vowel's spelling depends on
// its place in the word (start, inside, end), written by the script's own rule below.
var fromLatin = map[Script][][2]string{
	Hebrew: {{"sh", "ש"}, {"ch", "ח"}, {"kh", "ח"}, {"ts", "צ"}, {"tz", "צ"}, {"th", "ת"}, {"ph", "פ"},
		{"b", "ב"}, {"c", "ק"}, {"d", "ד"}, {"f", "פ"}, {"g", "ג"}, {"h", "ה"}, {"j", "ג"}, {"k", "ק"},
		{"l", "ל"}, {"m", "מ"}, {"n", "נ"}, {"p", "פ"}, {"q", "ק"}, {"r", "ר"}, {"s", "ס"}, {"t", "ת"},
		{"v", "ב"}, {"w", "ו"}, {"x", "קס"}, {"y", "י"}, {"z", "ז"}},
	Arabic: {{"sh", "ش"}, {"ch", "تش"}, {"kh", "خ"}, {"th", "ث"}, {"gh", "غ"}, {"dh", "ذ"},
		{"b", "ب"}, {"c", "ك"}, {"d", "د"}, {"f", "ف"}, {"g", "ج"}, {"h", "ه"}, {"j", "ج"}, {"k", "ك"},
		{"l", "ل"}, {"m", "م"}, {"n", "ن"}, {"p", "ب"}, {"q", "ق"}, {"r", "ر"}, {"s", "س"}, {"t", "ت"},
		{"v", "ف"}, {"w", "و"}, {"x", "كس"}, {"y", "ي"}, {"z", "ز"}},
	Cyrillic: {{"shch", "щ"}, {"sh", "ш"}, {"ch", "ч"}, {"zh", "ж"}, {"kh", "х"}, {"ts", "ц"}, {"tz", "ц"},
		{"ya", "я"}, {"yu", "ю"}, {"yo", "ё"}, {"a", "а"}, {"b", "б"}, {"c", "к"}, {"d", "д"}, {"e", "е"},
		{"f", "ф"}, {"g", "г"}, {"h", "х"}, {"i", "и"}, {"j", "дж"}, {"k", "к"}, {"l", "л"}, {"m", "м"},
		{"n", "н"}, {"o", "о"}, {"p", "п"}, {"q", "к"}, {"r", "р"}, {"s", "с"}, {"t", "т"}, {"u", "у"},
		{"v", "в"}, {"w", "в"}, {"x", "кс"}, {"y", "й"}, {"z", "з"}},
	Greek: {{"th", "θ"}, {"ch", "χ"}, {"ph", "φ"}, {"ps", "ψ"}, {"ks", "ξ"}, {"ou", "ου"},
		{"a", "α"}, {"b", "μπ"}, {"c", "κ"}, {"d", "ντ"}, {"e", "ε"}, {"f", "φ"}, {"g", "γ"}, {"h", ""},
		{"i", "ι"}, {"j", "τζ"}, {"k", "κ"}, {"l", "λ"}, {"m", "μ"}, {"n", "ν"}, {"o", "ο"}, {"p", "π"},
		{"q", "κ"}, {"r", "ρ"}, {"s", "σ"}, {"t", "τ"}, {"u", "ου"}, {"v", "β"}, {"w", "ου"}, {"x", "ξ"},
		{"y", "ι"}, {"z", "ζ"}},
}

// vowel writes a Latin vowel in a script without vowel letters (Hebrew, Arabic) by its place.
func vowel(to Script, v byte, start, end bool) string {
	if to == Hebrew {
		switch {
		case start && (v == 'i' || v == 'e'):
			return "אי"
		case start && (v == 'o' || v == 'u'):
			return "או"
		case start:
			return "א"
		case end && (v == 'a' || v == 'e'):
			return "ה"
		case v == 'i':
			return "י"
		case v == 'o' || v == 'u':
			return "ו"
		}
		return ""
	}
	switch { // Arabic
	case start && (v == 'i' || v == 'e'):
		return "إ"
	case start:
		return "ا"
	case v == 'a':
		return "ا"
	case v == 'i' || v == 'e':
		return "ي"
	}
	return "و"
}

var finals = map[rune]rune{'כ': 'ך', 'מ': 'ם', 'נ': 'ן', 'פ': 'ף', 'צ': 'ץ'}

func toScript(q string, to Script) string {
	table := fromLatin[to]
	if table == nil {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(q); {
		c := q[i]
		start := i == 0 || !isLatinLetter(q[i-1])
		if !isLatinLetter(c) {
			b.WriteByte(c)
			i++
			continue
		}
		wordEnd := func(n int) bool { return i+n >= len(q) || !isLatinLetter(q[i+n]) }
		if strings.IndexByte("aeiou", c) >= 0 && (to == Hebrew || to == Arabic) {
			b.WriteString(vowel(to, c, start, wordEnd(1)))
			i++
			continue
		}
		n := 0
		for _, p := range table {
			if strings.HasPrefix(q[i:], p[0]) {
				s := p[1]
				if to == Greek && s == "σ" && wordEnd(1) {
					s = "ς"
				}
				if f, ok := finals[[]rune(s + " ")[0]]; ok && to == Hebrew && wordEnd(len(p[0])) && len([]rune(s)) == 1 {
					s = string(f)
				}
				b.WriteString(s)
				n = len(p[0])
				break
			}
		}
		if n == 0 {
			b.WriteByte(c)
			n = 1
		}
		i += n
	}
	return b.String()
}

func isLatinLetter(c byte) bool { return c >= 'a' && c <= 'z' }
