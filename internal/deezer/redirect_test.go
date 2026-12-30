package deezer

import (
	"net/http"
	"net/url"
	"testing"
)

func TestRedirectRules(t *testing.T) {
	req := func(raw string) *http.Request {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Request{URL: u}
	}
	for _, c := range []struct {
		from, to     string
		public, safe bool // PublicRedirect and HTTPSRedirect accept it
	}{
		{"https://api.deezer.com/a", "https://www.deezer.com/b", true, true},
		{"https://api.deezer.com/a", "http://www.deezer.com/b", true, false},
		{"https://cdn.example/a", "http://192.168.1.1/admin", false, false},
		{"https://cdn.example/a", "https://localhost:8080/", false, false},
		{"https://cdn.example/a", "https://[::1]/", false, false},
		{"https://cdn.example/a", "ftp://cdn.example/a", false, false},
		{"http://127.0.0.1:4000/a", "http://127.0.0.1:4001/b", true, true}, // a local origin stays local
	} {
		via := []*http.Request{req(c.from)}
		if got := PublicRedirect(req(c.to), via) == nil; got != c.public {
			t.Errorf("PublicRedirect %s -> %s accepted %v, want %v", c.from, c.to, got, c.public)
		}
		if got := HTTPSRedirect(req(c.to), via) == nil; got != c.safe {
			t.Errorf("HTTPSRedirect %s -> %s accepted %v, want %v", c.from, c.to, got, c.safe)
		}
	}
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = req("https://a.example/")
	}
	if PublicRedirect(req("https://a.example/"), via) == nil {
		t.Error("an eleventh hop was accepted")
	}
}
