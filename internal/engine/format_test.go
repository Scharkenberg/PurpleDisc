package engine

import (
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
)

func TestStreamDetail(t *testing.T) {
	for _, c := range []struct {
		in   audio.StreamInfo
		want string
	}{
		{audio.StreamInfo{}, ""},
		{audio.StreamInfo{SampleRate: 44100}, "44.1 kHz"},
		{audio.StreamInfo{SampleRate: 48000}, "48 kHz"},
		{audio.StreamInfo{SampleRate: 44100, Bits: 16}, "44.1 kHz · 16-bit"},
		{audio.StreamInfo{SampleRate: 96000, Bits: 24}, "96 kHz · 24-bit"},
		{audio.StreamInfo{SampleRate: 44100, Profile: "HE-AAC v2"}, "44.1 kHz"}, // the profile is in the label
	} {
		if got := streamDetail(c.in); got != c.want {
			t.Errorf("streamDetail(%+v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The panel says each fact once: the profile in the label, the setting only for a track below it.
func TestDetailsOnce(t *testing.T) {
	he := audio.StreamInfo{SampleRate: 44100, Profile: "HE-AAC v2"}
	mp3 := audio.StreamInfo{SampleRate: 44100}
	for _, c := range []struct {
		name, format, setting string
		s                     audio.StreamInfo
		live                  bool
		want                  FormatDetails
	}{
		{"station", "AAC · 48 kbps", "MP3 · 128 kbps", he, true, FormatDetails{Label: "HE-AAC v2 · 48 kbps", Codec: "AAC", Detail: "44.1 kHz"}},
		{"track at the setting", "MP3 · 320 kbps", "MP3 · 320 kbps", mp3, false, FormatDetails{Label: "MP3 · 320 kbps", Codec: "MP3", Detail: "44.1 kHz"}},
		{"track below it", "MP3 · 320 kbps", "FLAC · lossless", mp3, false, FormatDetails{Label: "MP3 · 320 kbps", Codec: "MP3", Detail: "44.1 kHz", Setting: "FLAC · lossless"}},
		{"nothing plays", "", "FLAC · lossless", audio.StreamInfo{}, false, FormatDetails{}},
	} {
		if got := detailsOf(c.format, c.setting, c.s, c.live, false); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
