package lyricsx

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func TestParseLRC(t *testing.T) {
	got := ParseLRC("[ar:Daft Punk]\n[offset:+500]\n[00:01.50]One\r\n[00:03.5][01:02.123]Two\n[00:02.00]\nno stamp\n[xx:01.00]bad\n[00:04]Four")
	want := []deezer.LyricLine{{TimeMS: 1000, Text: "One"}, {TimeMS: 1500, Text: ""}, {TimeMS: 3000, Text: "Two"}, {TimeMS: 3500, Text: "Four"}, {TimeMS: 61623, Text: "Two"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// loopback answers /api/get from reply(query) and counts the requests.
func loopback(t *testing.T, reply func(q map[string][]string) (int, string)) *int {
	t.Helper()
	n := 0
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.Header.Get("User-Agent") == "" || r.URL.Path != "/api/get" {
			t.Errorf("request %s, agent %q", r.URL, r.Header.Get("User-Agent"))
		}
		code, body := reply(r.URL.Query())
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	_ = srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	prev := Base
	Base = srv.URL
	t.Cleanup(func() { Base = prev })
	return &n
}

// No match with the album: once more without it; the feat. tail is not sent; synced lines only
// within 2 s of the track's length.
func TestFindOrderAndDuration(t *testing.T) {
	n := loopback(t, func(q map[string][]string) (int, string) {
		if q["track_name"][0] != "Get Lucky" || q["duration"] == nil {
			t.Errorf("query %v", q)
		}
		if q["album_name"] != nil {
			return 404, `{"name":"TrackNotFound"}`
		}
		return 200, `{"duration":248,"plainLyrics":"Like the legend","syncedLyrics":"[00:01.00]Like the legend"}`
	})
	l, err := Find(context.Background(), Track{Artist: "Daft Punk", Title: "Get Lucky (feat. Pharrell Williams)", Album: "RAM", DurationMS: 248400})
	if err != nil || l == nil || len(l.Synced) != 1 || *n != 2 {
		t.Fatalf("%+v %v after %d requests", l, err, *n)
	}
	l, _ = Find(context.Background(), Track{Artist: "Daft Punk", Title: "Get Lucky", DurationMS: 251500})
	if l == nil || len(l.Synced) != 0 || l.Plain != "Like the legend" {
		t.Fatalf("3 s off: %+v, want the plain text only", l)
	}
}

func TestFindNone(t *testing.T) {
	loopback(t, func(map[string][]string) (int, string) { return 404, `{}` })
	if l, err := Find(context.Background(), Track{Artist: "A", Title: "B", DurationMS: 1000}); l != nil || err != nil {
		t.Fatalf("%+v %v", l, err)
	}
}
