package discovery

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// Configured peers are listed once each, with their /whoami identity; a peer without one is
// listed by its address. The second peer answers (with nothing) only after the first has
// answered, so the order is held by the peers. ProbePeers runs mDNS discovery for the whole
// timeout, so it is the test's length; a loopback reply misses it only under extreme load.
func TestProbePeersListsConfiguredPeers(t *testing.T) {
	answered := make(chan struct{})
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-PurpleDisc-Account") != "" {
			t.Errorf("%s sent the account id to an unauthenticated peer", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"Den","auth":"account","client":"tui","version":"9"}`))
		close(answered)
	}))
	defer answering.Close()
	late := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-answered
	}))
	defer late.Close()
	a := strings.TrimPrefix(answering.URL, "http://")
	l := strings.TrimPrefix(late.URL, "http://")
	t.Setenv("PURPLEDISC_CONNECT_PEERS", a+","+l+","+answering.URL)
	config.SetBaseDir(t.TempDir()) // never the real connect-peers.txt
	t.Cleanup(func() { config.SetBaseDir("") })

	devs, _ := ProbePeers(5*time.Second, 0)
	byAddr := map[string][]Device{}
	for _, d := range devs {
		byAddr[d.Addr] = append(byAddr[d.Addr], d)
	}
	if got := byAddr[a]; len(got) != 1 || got[0].Name != "Den" || got[0].Client != "tui" || got[0].Version != "9" {
		t.Fatalf("answering peer = %+v, want it once as Den (tui 9)", got)
	}
	if got := byAddr[l]; len(got) != 1 || got[0].Name != l || got[0].Client != "" {
		t.Fatalf("peer without an identity = %+v, want it once by its address", got)
	}
}

// A peer that does not answer is listed by its address once the timeout passed, instead of
// holding the list for the control client's 15 s.
func TestProbePeersListsASilentPeerAtTheTimeout(t *testing.T) {
	release := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer silent.Close()
	defer close(release)
	s := strings.TrimPrefix(silent.URL, "http://")
	t.Setenv("PURPLEDISC_CONNECT_PEERS", s)
	config.SetBaseDir(t.TempDir())
	t.Cleanup(func() { config.SetBaseDir("") })

	start := time.Now()
	devs, _ := ProbePeers(500*time.Millisecond, 0)
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("ProbePeers took %v with a silent peer, want about the timeout", took)
	}
	if len(devs) != 1 || devs[0].Addr != s || devs[0].Name != s || devs[0].Client != "" {
		t.Fatalf("silent peer = %+v, want it once by its address", devs)
	}
}

// A configured host name is the device the probe found under its address.
func TestFoundByIP(t *testing.T) {
	found := map[string]bool{"127.0.0.1:7654": true}
	if !foundByIP("localhost:7654", found) {
		t.Fatal("localhost:7654 not matched to 127.0.0.1:7654")
	}
	if foundByIP("localhost:7655", found) || foundByIP("127.0.0.1:7654", found) {
		t.Fatal("matched another port, or an address already compared as text")
	}
}
