package log

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	arl := strings.Repeat("0a1b", 48) // 192 hex characters
	for _, in := range []string{
		`Get "https://www.deezer.com/ajax/gw-light.php?method=x&api_token=SECRETVALUE&input=3": EOF`,
		`cookie arl=SECRETVALUE; sid=SECRETVALUE`,
		`{"license_token":"SECRETVALUE","x":1}`,
		`X-PurpleDisc-Token: SECRETVALUE`,
		`Authorization: Bearer SECRETVALUE`,
		`Authorization: Token SECRETVALUE`,
		`{"access_token": "SECRETVALUE"}`,
		`{"refreshToken":"SECRETVALUE"}`,
		"session " + arl + " refused",
	} {
		out := redact(in)
		if strings.Contains(out, "SECRETVALUE") || strings.Contains(out, arl) || !strings.Contains(out, "[redacted]") {
			t.Errorf("redact(%q) = %q", in, out)
		}
	}
	for _, in := range []string{
		"track 3135556 by Daft Punk: token bucket empty, method=song.getData",
		"live session: ended", "session: closed by the host",
	} {
		if redact(in) != in {
			t.Errorf("redact changed %q to %q", in, redact(in))
		}
	}
}

func BenchmarkRedact(b *testing.B) {
	for name, line := range map[string]string{
		"plain": "stream 3135556: read 65536 bytes at 1048576, buffer 4.2 s",
		"named": `Get "https://www.deezer.com/ajax/gw-light.php?method=x&api_token=SECRETVALUE&input=3": EOF`,
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				redact(line)
			}
		})
	}
}
