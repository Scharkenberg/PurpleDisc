package deezer

import "testing"

// A biography's few HTML tags become plain text for every host.
func TestBioText(t *testing.T) {
	if got := bioText("<p>One &amp; two</p><p>Three<br/>four</p>"); got != "One & two\nThree\nfour" {
		t.Fatalf("got %q", got)
	}
}
