package translit

import (
	"strings"
	"testing"
)

func TestBuiltInScripts(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Пусть всегда будет солнце", "Pust' vsegda budet solntse"},
		{"Ёлки-палки, ёжик!", "Yolki-palki, yozhik!"},
		{"ПРИВЕТ мир", "PRIVET mir"},
		{"Σ' αγαπώ, ουρανέ", "S' agapo, ourane"},
		{"사랑해요 너를", "saranghaeyo neoreul"},
		{"좋아 독립 신라 축하 많아", "joa dongnip silla chuka mana"},
		{"さようなら", "sayounara"},
		{"ラブソング ちょっと", "rabusongu chotto"},
		{"ティーンエイジャー", "tiin'eijaa"},
		{"Hello Мир baby", "Hello Mir baby"},
		{"Just Latin", ""},
		{"", ""},
		{"123 !?", ""},
	}
	for _, c := range cases {
		got := Lines([]string{c.in})
		s := ""
		if got != nil {
			s = got[0]
		}
		if s != c.want {
			t.Errorf("%q: got %q, want %q", c.in, s, c.want)
		}
	}
}

func TestSongDecidesReading(t *testing.T) {
	got := Lines([]string{"Слава Україні", "Гей, гей"})
	if want := []string{"Slava Ukrayini", "Hey, hey"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Ukrainian: got %q, want %q", got, want)
	}
	// Kana anywhere make the Han kanji, kept as they are, not read as Chinese.
	got = Lines([]string{"君の名は。", "愛"})
	if got == nil || got[0] != "君 no 名 ha." || got[1] != "" {
		t.Errorf("Japanese: got %q", got)
	}
	if Lines([]string{"Latin only", "still"}) != nil {
		t.Error("Latin song: got lines, want nil")
	}
}

func TestSystemScripts(t *testing.T) {
	defer SetBackend(backend.f)
	SetBackend(func(text, id string) string { return "<" + text + ">" })
	got := Lines([]string{"我爱你baby", "שלום world"})
	if got[0] != "<我爱你> baby" || got[1] != "<שלום> world" {
		t.Errorf("got %q", got)
	}
}

func TestNoSystemKeepsScript(t *testing.T) {
	defer SetBackend(backend.f)
	SetBackend(nil)
	if got := Lines([]string{"שלום"}); got != nil {
		t.Errorf("no backend: got %q, want nil", got)
	}
}
