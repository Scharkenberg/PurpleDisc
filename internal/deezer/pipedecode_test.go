package deezer

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// pipeReply is a Pipe reply of about 250 KB: a page of 1,500 items.
func pipeReply() []byte {
	var sb strings.Builder
	sb.WriteString(`{"data":{"page":{"items":[`)
	for i := range 1500 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"id":"%d","title":"Harder, Better, Faster, Stronger","cover":{"urls":["https://cdn-images.dzcdn.net/images/cover/2e018122cb56986277102d2041a592c8/250x250-000000-80-0-0.jpg"]}}`, i)
	}
	sb.WriteString(`]}}}`)
	return []byte(sb.String())
}

type pipePage struct {
	Page struct {
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Cover struct {
				URLs []string `json:"urls"`
			} `json:"cover"`
		} `json:"items"`
	} `json:"page"`
}

// The reply decoded once gives what the former two passes gave; errors and null data as before.
func TestDecodePipe(t *testing.T) {
	var out pipePage
	if tok, err := decodePipe("X", pipeReply(), &out, false); tok || err != nil || len(out.Page.Items) != 1500 || out.Page.Items[7].ID != "7" {
		t.Fatalf("%v %v %d", tok, err, len(out.Page.Items))
	}
	if _, err := decodePipe("X", []byte(`{"data":null,"errors":[{"message":"no"}]}`), &out, true); err == nil {
		t.Fatal("partial with no data: no error")
	}
	if _, err := decodePipe("X", []byte(`{"data":{"page":{}},"errors":[{"message":"no"}]}`), &out, true); err != nil {
		t.Fatalf("partial with data: %v", err)
	}
	if tok, _ := decodePipe("X", []byte(`{"data":null,"errors":[{"message":"x","extensions":{"type":"JwtTokenExpiredError"}}]}`), nil, false); !tok {
		t.Fatal("token error missed")
	}
	if _, err := decodePipe("X", []byte(`<html>`), nil, false); err != errUnreadable {
		t.Fatalf("html: %v", err)
	}
}

func BenchmarkPipeDecode(b *testing.B) {
	reply := pipeReply()
	b.SetBytes(int64(len(reply)))
	b.ReportAllocs()
	for b.Loop() {
		var out pipePage
		_, _ = decodePipe("X", reply, &out, false)
	}
}

// The former decode: the reply with its data as raw bytes, then the data again.
func BenchmarkPipeDecodeTwoPass(b *testing.B) {
	reply := pipeReply()
	b.SetBytes(int64(len(reply)))
	b.ReportAllocs()
	for b.Loop() {
		var r struct {
			Data   json.RawMessage `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		var out pipePage
		_ = json.Unmarshal(reply, &r)
		_ = json.Unmarshal(r.Data, &out)
	}
}
