package translit

import "strings"

// Korean in the Revised Romanization, as it is sung: a final consonant carries over to a
// syllable that starts with a vowel, and the common sound changes between syllables apply.

var hInitial = [19]string{"g", "kk", "n", "d", "tt", "r", "m", "b", "pp", "s", "ss", "", "j", "jj", "ch", "k", "t", "p", "h"}

var hVowel = [21]string{"a", "ae", "ya", "yae", "eo", "e", "yeo", "ye", "o", "wa", "wae", "oe", "yo", "u", "wo", "we", "wi", "yu", "eu", "ui", "i"}

// hFinal is each final consonant as it sounds at the end of a syllable, and split into what
// stays and what carries over before a vowel.
var hFinal = [28]struct{ coda, stay, carry string }{
	{"", "", ""}, {"k", "", "g"}, {"k", "", "kk"}, {"k", "k", "s"}, {"n", "", "n"}, {"n", "n", "j"},
	{"n", "", "n"}, {"t", "", "d"}, {"l", "", "r"}, {"k", "l", "g"}, {"m", "l", "m"}, {"l", "l", "b"},
	{"l", "l", "s"}, {"l", "l", "t"}, {"p", "l", "p"}, {"l", "", "r"}, {"m", "", "m"}, {"p", "", "b"},
	{"p", "p", "s"}, {"t", "", "s"}, {"t", "", "ss"}, {"ng", "ng", ""}, {"t", "", "j"}, {"t", "", "ch"},
	{"k", "", "k"}, {"t", "", "t"}, {"p", "", "p"}, {"t", "", ""},
}

const (
	lSilent = 11 // ㅇ as an initial
	lR      = 5  // ㄹ
	lN      = 2  // ㄴ
	lM      = 6  // ㅁ
	lH      = 18 // ㅎ
	tH      = 27 // ㅎ as a final
)

func hangul(s string) string {
	rs := []rune(s)
	syl := func(i int) (l, v, t int, ok bool) {
		if i >= len(rs) || rs[i] < 0xAC00 || rs[i] > 0xD7A3 {
			return 0, 0, 0, false
		}
		n := int(rs[i] - 0xAC00)
		return n / 588, n % 588 / 28, n % 28, true
	}
	var b strings.Builder
	carried := "" // the consonant a previous syllable gave this one; "-" for none
	for i, r := range rs {
		l, v, t, ok := syl(i)
		if !ok {
			b.WriteRune(r)
			carried = ""
			continue
		}
		init := hInitial[l]
		if carried != "" {
			init = strings.TrimPrefix(carried, "-")
		}
		carried = ""
		coda := hFinal[t].coda
		if nl, _, _, next := syl(i + 1); next && t != 0 {
			switch {
			case nl == lSilent && t != 21:
				coda = hFinal[t].stay
				carried = "-" + hFinal[t].carry
			case (t == tH || t == 6 || t == 15) && (nl == 0 || nl == 3 || nl == 12): // ㅎ makes the next one aspirated
				coda = map[int]string{6: "n", 15: "l", tH: ""}[t]
				carried = "-" + map[int]string{0: "k", 3: "t", 12: "ch"}[nl]
			case nl == lH && (coda == "k" || coda == "t" || coda == "p"): // and so does a ㅎ after one
				carried = "-" + coda
				coda = ""
			case nl == lR && (coda == "l" || coda == "n"):
				coda, carried = "l", "-l"
			case nl == lR:
				carried = "-n"
				coda = nasal(coda)
			case nl == lN || nl == lM:
				coda = nasal(coda)
			}
		}
		b.WriteString(init + hVowel[v] + coda)
	}
	return b.String()
}

// nasal is a final stop before a nasal: k, t and p become ng, n and m.
func nasal(coda string) string {
	switch coda {
	case "k":
		return "ng"
	case "t":
		return "n"
	case "p":
		return "m"
	}
	return coda
}

// Japanese kana in Hepburn, without long-vowel marks.

var kanaBase = map[rune]string{
	'あ': "a", 'い': "i", 'う': "u", 'え': "e", 'お': "o",
	'か': "ka", 'き': "ki", 'く': "ku", 'け': "ke", 'こ': "ko",
	'が': "ga", 'ぎ': "gi", 'ぐ': "gu", 'げ': "ge", 'ご': "go",
	'さ': "sa", 'し': "shi", 'す': "su", 'せ': "se", 'そ': "so",
	'ざ': "za", 'じ': "ji", 'ず': "zu", 'ぜ': "ze", 'ぞ': "zo",
	'た': "ta", 'ち': "chi", 'つ': "tsu", 'て': "te", 'と': "to",
	'だ': "da", 'ぢ': "ji", 'づ': "zu", 'で': "de", 'ど': "do",
	'な': "na", 'に': "ni", 'ぬ': "nu", 'ね': "ne", 'の': "no",
	'は': "ha", 'ひ': "hi", 'ふ': "fu", 'へ': "he", 'ほ': "ho",
	'ば': "ba", 'び': "bi", 'ぶ': "bu", 'べ': "be", 'ぼ': "bo",
	'ぱ': "pa", 'ぴ': "pi", 'ぷ': "pu", 'ぺ': "pe", 'ぽ': "po",
	'ま': "ma", 'み': "mi", 'む': "mu", 'め': "me", 'も': "mo",
	'や': "ya", 'ゆ': "yu", 'よ': "yo",
	'ら': "ra", 'り': "ri", 'る': "ru", 'れ': "re", 'ろ': "ro",
	'わ': "wa", 'ゐ': "i", 'ゑ': "e", 'を': "o", 'ん': "n", 'ゔ': "vu",
	'ぁ': "a", 'ぃ': "i", 'ぅ': "u", 'ぇ': "e", 'ぉ': "o", 'ゃ': "ya", 'ゅ': "yu", 'ょ': "yo",
	'ゎ': "wa", 'ゕ': "ka", 'ゖ': "ke",
	'ヷ': "va", 'ヸ': "vi", 'ヹ': "ve", 'ヺ': "vo",
}

func kanaRomaji(r rune) (string, bool) {
	if r >= 0x30A1 && r <= 0x30F6 { // katakana: the hiragana 0x60 below
		r -= 0x60
	}
	s, ok := kanaBase[r]
	return s, ok
}

func smallY(r rune) bool     { return strings.ContainsRune("ゃゅょャュョ", r) }
func smallVowel(r rune) bool { return strings.ContainsRune("ぁぃぅぇぉァィゥェォ", r) }

func kana(s string) string {
	var out []string // one syllable each
	double := false
	for _, r := range s {
		switch r {
		case 'っ', 'ッ':
			double = true
			continue
		case 'ー':
			if n := len(out); n > 0 {
				if v := lastVowel(out[n-1]); v != "" {
					out[n-1] += v
				}
			}
			continue
		}
		syl, ok := kanaRomaji(r)
		if !ok {
			out = append(out, string(r))
			double = false
			continue
		}
		if n := len(out); n > 0 && (smallY(r) || smallVowel(r)) {
			p := out[n-1]
			switch {
			case smallY(r) && strings.HasSuffix(p, "i") && len(p) > 1:
				if p == "shi" || p == "chi" || p == "ji" {
					out[n-1] = p[:len(p)-1] + syl[1:] // sha, cho, ju
				} else {
					out[n-1] = p[:len(p)-1] + syl // kya, ryu
				}
				continue
			case smallVowel(r) && p == "u":
				out[n-1] = "w" + syl // wi, we
				continue
			case smallVowel(r) && p == "i":
				out[n-1] = "y" + syl // ye
				continue
			case smallVowel(r) && len(p) > 1 && lastVowel(p) != "":
				out[n-1] = p[:len(p)-1] + syl // fa, ti, di, she, che
				continue
			}
		}
		if double {
			if strings.HasPrefix(syl, "ch") {
				syl = "t" + syl
			} else if c := syl[0]; !strings.ContainsRune("aiueon", rune(c)) {
				syl = string(c) + syl
			}
			double = false
		}
		out = append(out, syl)
	}
	// ん before a vowel or y is written n' so it is not read as the next syllable.
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "n" && out[i+1] != "" && strings.ContainsRune("aiueoy", rune(out[i+1][0])) {
			out[i] = "n'"
		}
	}
	return strings.Join(out, "")
}

func lastVowel(s string) string {
	if s == "" {
		return ""
	}
	if c := s[len(s)-1]; strings.ContainsRune("aiueo", rune(c)) {
		return string(c)
	}
	return ""
}
