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

// An equalizer preset's name comes translated from the engine, for every app (each built its
// own English from the id).
func TestTextNamesEQPresets(t *testing.T) {
	if got := Text("eq.bass-boost", "de"); got != "Mehr Bass" {
		t.Errorf("eq.bass-boost in de = %q", got)
	}
	if got := Text("eq.flat", "en"); got != "Flat" {
		t.Errorf("eq.flat = %q", got)
	}
	if got := Text("eq.nope", "en"); got != "" {
		t.Errorf("unknown preset = %q", got)
	}
}

// An episode refuses the song-only actions (each sent its id to a track call) and keeps the rest.
func TestEpisodeRefusals(t *testing.T) {
	for _, a := range []string{ActLike, ActPlaylist, ActDownload, ActOffline, ActRadio} {
		if Refusal("episode", a) != ReasonEpisode {
			t.Errorf("%s allowed for an episode", a)
		}
	}
	for _, a := range []string{ActSeek, ActQueue, ActShuffle, ActRepeat} {
		if Refusal("episode", a) != "" {
			t.Errorf("%s refused for an episode", a)
		}
	}
	if RefusalText(ReasonEpisode, "de") == RefusalText(ReasonEpisode, "en") || RefusalText(ReasonEpisode, "en") != "Not for a podcast episode" {
		t.Errorf("episode refusal text: %q / %q", RefusalText(ReasonEpisode, "en"), RefusalText(ReasonEpisode, "de"))
	}
}

// No audio output at sign-in has its own sentence (the phone and TV said the sign-in failed).
func TestTextNoAudio(t *testing.T) {
	if got := Text("errornoaudio", "de"); got != "Es wurde kein Audioausgabegerät gefunden." {
		t.Errorf("errornoaudio in de = %q", got)
	}
}
