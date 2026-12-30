package deezer

import "testing"

// A channel as the gateway's page.get answers it (the web player's form): sections by layout, items
// by kind with their pictures, a section's "View all" page; an external link keeps its address.
func TestParseChannel(t *testing.T) {
	reply := `{"error":[],"results":{"title":"My Deezer Year","masthead":{"title":"Year","background_color":"#123456","pictures":[{"type":"misc","md5":"m1"}]},"sections":[
		{"layout":"horizontal-grid","title":"Dropped!","subtitle":"Dive in","items":[
			{"type":"external-link","id":"x","title":"See your stats!","target":"/story/mdy","background_color":"#F4F4F4","pictures":[{"type":"misc","md5":"a1"}]},
			{"type":"external-link","id":"y","title":"Elsewhere","target":"https://example.com/z"}]},
		{"layout":"horizontal-grid","title":"Best of","related":{"target":"/channels/module/8b51","label":"View all"},"hasMoreItems":true,"items":[
			{"type":"playlist","id":"159","title":"2026 Rock","subtitle":"100 tracks","target":"/playlist/159","pictures":[{"type":"playlist","md5":"p1"}]},
			{"type":"artist","id":"27","title":"Band","target":"/artist/27","pictures":[{"type":"artist","md5":"r1"}]},
			{"type":"show","id":"10","title":"Talk","target":"/show/10"}]},
		{"layout":"horizontal-grid","title":"Empty","items":[]}]}}`
	ch, err := parseChannel("channels/mydeezeryear", []byte(reply))
	if err != nil {
		t.Fatal(err)
	}
	if ch.Title != "Year" || ch.Background != "#123456" || ch.Picture != "https://e-cdns-images.dzcdn.net/images/misc/m1/1000x1000-000000-80-0-0.jpg" || len(ch.Sections) != 2 {
		t.Fatalf("channel = %+v", ch)
	}
	a, b := ch.Sections[0], ch.Sections[1]
	if a.Items[0].Kind != "story" || a.Items[0].ID != "mdy" || a.Items[0].Color != "#F4F4F4" || a.Items[1].Kind != "" || a.Items[1].Link != "https://example.com/z" {
		t.Errorf("links = %+v", a.Items)
	}
	if b.More != "channels/module/8b51" || b.Items[0].Kind != "playlist" || b.Items[0].Picture != "https://e-cdns-images.dzcdn.net/images/playlist/p1/500x500-000000-80-0-0.jpg" ||
		!b.Items[1].Round || b.Items[2].Kind != "podcast" || b.Items[2].Picture != "" {
		t.Errorf("section = %+v", b)
	}
	if _, err := parseChannel("x", []byte(`{"error":[],"results":null}`)); err == nil {
		t.Error("no page: no error")
	}
}
