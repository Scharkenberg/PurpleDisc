package engine

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/lyricsx"
)

// The lyrics order: Deezer (on Free: not in the offer, then only whether lyrics exist), then
// LRCLIB when the setting is on; off, private or offline asks LRCLIB nothing.
func TestLyricsOrder(t *testing.T) {
	fd := offlineEngine(t, "1001")
	t.Cleanup(func() { forgetLyrics(); SetLyricsOther(false); SetPrivate(false); SetOfflineMode(false) })
	fd.mu.Lock()
	fd.pipe = func(op string) string {
		switch op {
		case "GetLyrics":
			return `{"data":{"track":{"id":"1","lyrics":null}},"errors":[{"message":"Lyrics content is not available with your offer"}]}`
		case "LyricsID":
			return `{"data":{"track":{"id":"1","lyrics":{"id":"9"}}}}`
		}
		return ""
	}
	fd.mu.Unlock()
	var asked atomic.Int32
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`{"duration":200,"plainLyrics":"Hello","syncedLyrics":"[00:01.00]Hello"}`))
	}))
	_ = srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	prev := lyricsx.Base
	lyricsx.Base = srv.URL
	t.Cleanup(func() { lyricsx.Base = prev })

	SetLyricsOther(false)
	if _, err := Lyrics("101"); !errors.Is(err, deezer.ErrOffer) || ErrorKind(err) != "offer" {
		t.Fatalf("off: %v", err)
	}
	if _, err := Lyrics("102"); !errors.Is(err, deezer.ErrOffer) {
		t.Fatalf("second track: %v", err)
	}
	fd.mu.Lock()
	ops := slices.Clone(fd.pipeOps)
	fd.mu.Unlock()
	if !slices.Equal(ops[len(ops)-2:], []string{"GetLyrics", "LyricsID"}) || asked.Load() != 0 {
		t.Fatalf("pipe %v, lrclib asked %d times", ops, asked.Load())
	}

	SetLyricsOther(true)
	SetPrivate(true)
	if _, err := Lyrics("103"); !errors.Is(err, deezer.ErrOffer) || asked.Load() != 0 {
		t.Fatalf("private: %v, lrclib asked %d times", err, asked.Load())
	}
	SetPrivate(false)
	got, err := Lyrics("103")
	if err != nil || got.Source != "lrclib" || len(got.Synced) != 1 || asked.Load() != 1 {
		t.Fatalf("on: %+v %v, lrclib asked %d times", got, err, asked.Load())
	}
	if _, _ = Lyrics("103"); asked.Load() != 1 {
		t.Fatal("kept lyrics asked again")
	}
	SetOfflineMode(true)
	if _, err := Lyrics("104"); !errors.Is(err, ErrOfflineMode) || asked.Load() != 1 {
		t.Fatalf("offline: %v, lrclib asked %d times", err, asked.Load())
	}
}
