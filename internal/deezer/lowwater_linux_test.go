//go:build linux

package deezer

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// A whole body arrives through real sockets with the mark set between its head and tail, over
// HTTP/1.1 and HTTP/2, and the mark is back at one byte afterwards.
func TestLowWaterRealSocket(t *testing.T) {
	data := make([]byte, 6<<20)
	for i := range data {
		data[i] = byte(i * 7)
	}
	for _, h2 := range []bool{false, true} {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			// Small writes, so the body arrives in many pieces.
			for b := data; len(b) > 0; b = b[min(len(b), 8<<10):] {
				if _, err := w.Write(b[:min(len(b), 8<<10)]); err != nil {
					return
				}
			}
		}))
		srv.EnableHTTP2 = h2
		srv.StartTLS()
		prevT := SetTransport(srv.Client().Transport)
		var marks []int
		prevM := setMark
		setMark = func(rc syscall.RawConn, want int) int {
			got := setLowWater(rc, want)
			marks = append(marks, got)
			return got
		}
		var sink bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, _, err := Resume{
			URL: srv.URL,
			Pump: func(body io.Reader, buf []byte, consumed *int64, skip int64) (bool, error) {
				n, err := io.CopyBuffer(&sink, body, buf)
				*consumed += n
				return err == nil, err
			},
			WaitNetwork: func(int) bool { return false },
		}.Run(ctx)
		cancel()
		setMark = prevM
		SetTransport(prevT)
		srv.Close()
		if err != nil {
			t.Fatalf("h2=%v: %v", h2, err)
		}
		if !bytes.Equal(sink.Bytes(), data) {
			t.Fatalf("h2=%v: the body changed (%d bytes)", h2, sink.Len())
		}
		if len(marks) < 2 || marks[0] <= 1 || marks[len(marks)-1] != 1 {
			t.Fatalf("h2=%v: marks %v, want a batch, then 1", h2, marks)
		}
	}
}
