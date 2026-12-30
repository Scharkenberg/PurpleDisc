package engine

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/lyricsx"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/scrobble"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
)

// publishedHosts reads the list in PRIVACY.md (between the hosts markers): each `host` in
// backticks, "*." for any subdomain.
func publishedHosts(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "PRIVACY.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i, j := strings.Index(s, "<!-- hosts:"), strings.Index(s, "<!-- /hosts -->")
	if i < 0 || j < i {
		t.Fatal("PRIVACY.md has no hosts list")
	}
	var out []string
	for _, m := range regexp.MustCompile("`([a-z0-9*.-]+\\.[a-z]+)`").FindAllStringSubmatch(s[i:j], -1) {
		out = append(out, m[1])
	}
	if len(out) < 5 {
		t.Fatalf("hosts list too short: %v", out)
	}
	return out
}

func hostPublished(host string, list []string) bool {
	for _, h := range list {
		if h == host || strings.HasPrefix(h, "*.") && strings.HasSuffix(host, h[1:]) {
			return true
		}
	}
	return false
}

// The engine names no internet host outside PRIVACY.md's list in its code: every URL
// literal of the engine's Go sources (not tests) is checked.
func TestEngineHostsArePublished(t *testing.T) {
	list := publishedHosts(t)
	re := regexp.MustCompile(`"(?:https?|wss?)://([a-zA-Z0-9.*-]+\.[a-z]{2,})`)
	for _, dir := range []string{"internal", "corelib", "mobile"} {
		root := filepath.Join("..", "..", dir)
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				if !hostPublished(strings.ToLower(m[1]), list) {
					t.Errorf("%s names %s, which PRIVACY.md does not list", p, m[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// What the engine asks over its transport goes to published hosts only: a recording round
// tripper answers every request (nothing leaves the machine) while the Deezer client, the
// lyrics lookup, scrobbling, the update check and a cover fetch run.
func TestEngineContactsPublishedHostsOnly(t *testing.T) {
	list := publishedHosts(t)
	var mu sync.Mutex
	seen := map[string]bool{}
	prev := deezer.SetTransport(rtRecord(func(r *http.Request) {
		mu.Lock()
		seen[r.URL.Hostname()] = true
		mu.Unlock()
	}))
	t.Cleanup(func() { deezer.SetTransport(prev) })

	c := deezer.New("arl-for-the-test")
	_ = c.Login()
	_, _ = c.Search("x")
	_, _ = c.Track("1")
	_, _ = c.TrackInfo("1")
	_, _ = c.Lyrics("1")
	_, _ = c.Profiles()
	_, _ = c.RecentPlays(1)
	_, _ = lyricsx.Find(context.Background(), lyricsx.Track{Artist: "a", Title: "t", DurationMS: 1000})
	_ = scrobble.ListenBrainzNowPlaying("token", scrobble.Track{Artist: "a", Title: "t", Duration: 1})
	_, _ = update.Check("4.0.0")
	_, _ = Fetch("https://e-cdns-images.dzcdn.net/images/cover/x/250x250-000000-80-0-0.jpg")

	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 4 {
		t.Fatalf("too few hosts reached through the transport to prove anything: %v", seen)
	}
	for h := range seen {
		if !hostPublished(h, list) {
			t.Errorf("the engine contacted %s, which PRIVACY.md does not list", h)
		}
	}
	t.Logf("hosts contacted: %v", seen)
}

// rtRecord answers every request with an empty JSON object and tells fn about it.
type rtRecord func(*http.Request)

func (f rtRecord) RoundTrip(r *http.Request) (*http.Response, error) {
	f(r)
	return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}
