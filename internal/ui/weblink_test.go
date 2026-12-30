package ui

import "testing"

// Links from replies open only as web pages: never a file, a share or another protocol.
func TestWebLinkOnlyOpensWebPages(t *testing.T) {
	for link, want := range map[string]bool{
		"https://www.deezer.com/album/1": true,
		"http://example.com":             true,
		"file:///C:/Windows/notepad.exe": false,
		`\\server\share\x.exe`:           false,
		"ms-settings:privacy":            false,
		"/album/1":                       false,
		"https:///nohost":                false,
	} {
		if got := webLink(link); got != want {
			t.Errorf("webLink(%q) = %v, want %v", link, got, want)
		}
	}
}
