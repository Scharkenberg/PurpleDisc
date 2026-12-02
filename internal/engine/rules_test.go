package engine

import "testing"

// The chip every app shows is the label's codec, decided here once.
func TestChipOf(t *testing.T) {
	for label, want := range map[string]string{
		"": "", "MP3 · 320 kbps": "MP3", "FLAC · lossless": "FLAC", "AAC · 64 kbps": "AAC", "OPUS": "OPUS",
	} {
		if got := chipOf(label); got != want {
			t.Errorf("chipOf(%q) = %q, want %q", label, got, want)
		}
	}
}
