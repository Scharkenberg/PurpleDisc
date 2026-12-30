package deezer

import (
	"strings"
	"testing"
)

// gwBody is a gateway reply of about n bytes, its error first as the gateway writes it.
func gwBody(n int) []byte {
	var b strings.Builder
	b.WriteString(`{"error":[],"results":{"data":[`)
	row := `{"SNG_ID":"3135556","SNG_TITLE":"Harder, Better, Faster, Stronger","ART_NAME":"Daft Punk","DURATION":"224"},`
	for b.Len() < n {
		b.WriteString(row)
	}
	b.WriteString(`{}]}}`)
	return []byte(b.String())
}

func TestGwError(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`{"error":[],"results":{}}`, ""},
		{`{"error":{},"results":{}}`, ""},
		{`{"results":{},"error":[]}`, ""},
		{`{"error":{"VALID_TOKEN_REQUIRED":"Invalid CSRF token"},"results":{}}`, `{"VALID_TOKEN_REQUIRED":"Invalid CSRF token"}`},
		{`{"results":{},"error":{"DATA_ERROR":"song not found"}}`, `{"DATA_ERROR":"song not found"}`},
		{`{"error":null}`, ""},
		{`not json`, ""},
		{`{"results":{}}`, ""},
	} {
		if got := gwError([]byte(c.body)); got != c.want {
			t.Errorf("gwError(%s) = %q, want %q", c.body, got, c.want)
		}
	}
}

// An 18 MB page (a long playlist): only its leading error member is read.
func BenchmarkGwError(b *testing.B) {
	body := gwBody(18 << 20)
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for b.Loop() {
		gwError(body)
	}
}
