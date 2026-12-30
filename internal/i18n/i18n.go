// Package i18n is a gettext-style translation layer for the TUI and control API
// status strings: embedded JSON catalogs keyed by the English source string, which is
// also the fallback. SetLocale swaps the catalog atomically.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed locales/*.json
var localesFS embed.FS

// catalog is one locale's flat msgid -> msgstr map plus its language code.
type catalog struct {
	code    string
	strings map[string]string
}

// slot is one embedded locale, parsed on first use: a process that stays in English never
// parses the other nine.
type slot struct {
	once sync.Once
	cat  *catalog
}

// catalogs holds a slot per embedded locale, keyed by language code. The map is filled in
// init and never changed afterwards, so reads need no lock.
var catalogs = map[string]*slot{}

// catalogFor is the parsed catalog of code, or nil when none is shipped or it does not parse.
func catalogFor(code string) *catalog {
	s := catalogs[code]
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		b, err := localesFS.ReadFile("locales/" + code + ".json")
		if err != nil {
			return
		}
		var m map[string]string
		if json.Unmarshal(b, &m) != nil {
			return
		}
		s.cat = &catalog{code: code, strings: m}
	})
	return s.cat
}

// current is the active catalog, swapped atomically by SetLocale.
var current atomic.Pointer[catalog]

// supported is the fixed set of shipped locales with native display names, in a
// stable order (source language first).
var supported = []LocaleInfo{
	{Code: "en", Name: "English"},
	{Code: "zh", Name: "中文"},
	{Code: "hi", Name: "हिन्दी"},
	{Code: "es", Name: "Español"},
	{Code: "fr", Name: "Français"},
	{Code: "ar", Name: "العربية"},
	{Code: "ru", Name: "Русский"},
	{Code: "he", Name: "עברית"},
	{Code: "sq", Name: "Shqip"},
	{Code: "de", Name: "Deutsch"},
}

// LocaleInfo is a supported language: its BCP-47-ish code and native display name.
type LocaleInfo struct {
	Code string
	Name string
}

func init() {
	entries, err := localesFS.ReadDir("locales")
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".json") {
				continue
			}
			catalogs[strings.TrimSuffix(name, ".json")] = &slot{}
		}
	}
	if en := catalogFor("en"); en != nil {
		current.Store(en)
	} else {
		// Never happens in a correctly built binary (en.json is embedded), but
		// keep T working (returns the key) rather than nil-panicking.
		current.Store(&catalog{code: "en", strings: map[string]string{}})
	}
}

// T returns the translation for key in the active locale, or key itself (the
// English source) when there is no non-empty translation.
func T(key string) string {
	if cat := current.Load(); cat != nil {
		if s, ok := cat.strings[key]; ok && s != "" {
			return s
		}
	}
	return key
}

// TIn is key in the language of locale (parsed as SetLocale parses it), whatever the active
// one: a host of the engine asks in its own UI language.
func TIn(locale, key string) string {
	if cat := catalogFor(parseLocale(locale)); cat != nil {
		if s, ok := cat.strings[key]; ok && s != "" {
			return s
		}
	}
	return key
}

// Tf is T followed by fmt.Sprintf, for messages with format placeholders.
func Tf(key string, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}

// Tn returns a plural-aware translation of singular (falling back to plural with the
// English rule); n is the first format argument. Variants are stored under
// "<singular>|<category>" keys (CLDR cardinal categories).
func Tn(singular, plural string, n int, args ...any) string {
	cat := current.Load()
	code := "en"
	if cat != nil {
		code = cat.code
	}
	category := pluralCategory(code, n)
	template := ""
	if cat != nil {
		if s, ok := cat.strings[singular+"|"+category]; ok && s != "" {
			template = s
		}
	}
	if template == "" {
		// English source fallback (one/other).
		if n == 1 {
			template = singular
		} else {
			template = plural
		}
	}
	all := make([]any, 0, len(args)+1)
	all = append(all, n)
	all = append(all, args...)
	return fmt.Sprintf(template, all...)
}

// pluralCategory returns the CLDR cardinal plural category for n in the given
// locale, restricted to integer counts (v = 0). Unknown locales use the English
// rule.
func pluralCategory(code string, n int) string {
	if n < 0 {
		n = -n
	}
	switch code {
	case "zh":
		return "other"
	case "es", "en", "sq", "de":
		if n == 1 {
			return "one"
		}
		return "other"
	case "hi", "fr":
		// one: i = 0 or n = 1  (fr: i = 0,1), identical for non-negative ints.
		if n == 0 || n == 1 {
			return "one"
		}
		return "other"
	case "ru":
		mod10 := n % 10
		mod100 := n % 100
		switch {
		case mod10 == 1 && mod100 != 11:
			return "one"
		case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
			return "few"
		default:
			return "many"
		}
	case "he":
		switch n {
		case 1:
			return "one"
		case 2:
			return "two"
		}
		return "other"
	case "ar":
		mod100 := n % 100
		switch {
		case n == 0:
			return "zero"
		case n == 1:
			return "one"
		case n == 2:
			return "two"
		case mod100 >= 3 && mod100 <= 10:
			return "few"
		case mod100 >= 11 && mod100 <= 99:
			return "many"
		default:
			return "other"
		}
	default:
		if n == 1 {
			return "one"
		}
		return "other"
	}
}

// SetLocale switches the active catalog. code may be a bare language code ("fr")
// or a fuller locale ("fr_FR.UTF-8", "zh-Hans"); it is parsed down to a shipped
// language, falling back to English when unknown or empty.
func SetLocale(code string) {
	lc := parseLocale(code)
	if lc == "" {
		lc = "en"
	}
	if cat := catalogFor(lc); cat != nil {
		current.Store(cat)
		return
	}
	if en := catalogFor("en"); en != nil {
		current.Store(en)
	}
}

// Locale returns the active language code.
func Locale() string {
	if cat := current.Load(); cat != nil {
		return cat.code
	}
	return "en"
}

// RTL reports whether the active language is written right to left.
func RTL() bool {
	l := Locale()
	return l == "ar" || l == "he"
}

// Available returns the shipped locales (code + native display name) in a stable
// order, source language first.
func Available() []LocaleInfo {
	out := make([]LocaleInfo, len(supported))
	copy(out, supported)
	return out
}

// DetectLocale inspects the standard locale environment variables (in POSIX
// precedence order) and returns the first shipped language they name; when they name
// none, the system's display languages (Windows), else "en".
func DetectLocale() string {
	for _, env := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		// LANGUAGE may hold a colon-separated priority list.
		for _, part := range strings.Split(v, ":") {
			if lc := parseLocale(part); lc != "" {
				return lc
			}
		}
	}
	for _, l := range systemLanguages() {
		if lc := parseLocale(l); lc != "" {
			return lc
		}
	}
	return "en"
}

// parseLocale reduces a locale string ("fr_FR.UTF-8", "zh-Hans", "es") to a shipped
// language code by its primary subtag, or "" when none matches. All Chinese variants
// map to zh (Simplified).
func parseLocale(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "-", "_")
	lang := strings.ToLower(s)
	if i := strings.IndexByte(lang, '_'); i >= 0 {
		lang = lang[:i]
	}
	switch lang {
	case "en", "zh", "hi", "es", "fr", "ar", "ru", "he", "sq", "de":
		return lang
	case "iw":
		return "he"
	}
	return ""
}

var weekdays = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// Weekday is day i of the week's short name, Monday first, in the user's language.
func Weekday(i int) string { return T(weekdays[i%7]) }
