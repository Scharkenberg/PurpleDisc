package deezer

import (
	"errors"
	"testing"
	"time"
)

// Pipe's two lyrics refusals are final: none for the track is empty lyrics, none in the offer is
// ErrOffer; gw is asked only when Pipe itself fails. Replies as Pipe gave them on 2026-12-07
// (Deezer Free).
func TestLyricsPipeAnswers(t *testing.T) {
	cases := []struct {
		name, reply string
		want        error
		plain       string
		gw          int
	}{
		{"offer", `{"data":{"track":{"id":"4323778432","lyrics":null}},"errors":[{"message":"Lyrics content is not available with your offer","path":["track","lyrics","text"]},{"message":"Lyrics content is not available with your offer","path":["track","lyrics","synchronizedLines"]}]}`, ErrOffer, "", 0},
		{"none", `{"data":{"track":{"id":"916424","lyrics":null}},"errors":[{"message":"Lyrics does not exists","path":["track","lyrics"]}]}`, nil, "", 0},
		{"lyrics", `{"data":{"track":{"id":"3135556","lyrics":{"id":"2780622","text":"Work it","synchronizedLines":[{"line":"Work it","milliseconds":1000}]}}}}`, nil, "Work it", 0},
		{"pipe down", `<html>bad gateway</html>`, nil, "from gw", 1},
	}
	for _, tc := range cases {
		gw := 0
		f := &pipeFake{ttl: time.Hour,
			reply: func(string, map[string]any) string { return tc.reply },
			gwReply: func(method, _ string) string {
				gw++
				return `{"error":[],"results":{"LYRICS_TEXT":"from gw"}}`
			}}
		l, err := f.client().Lyrics("1")
		if !errors.Is(err, tc.want) || gw != tc.gw {
			t.Errorf("%s: err %v, %d gw calls; want %v, %d", tc.name, err, gw, tc.want, tc.gw)
			continue
		}
		if err == nil && (l == nil || l.Plain != tc.plain) {
			t.Errorf("%s: lyrics %+v, want plain %q", tc.name, l, tc.plain)
		}
	}
}
