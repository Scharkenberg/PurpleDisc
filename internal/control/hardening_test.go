package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// hardServer is a same-account server of account 42 with the web remote's pairing.
func hardServer(t *testing.T, requirePairing bool) *Server {
	t.Helper()
	s := New(Config{Addr: "127.0.0.1:0", SameAccountOnly: true, WebRemote: true, RequirePairing: requirePairing},
		func() State { return State{State: "stopped"} },
		func() Account { return Account{UserID: "42", Name: "A"} }, Commands{}, nil)
	if err := s.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

// injectSession plants a session with the given expiry.
func (s *Server) injectSession(tok string, exp time.Time) {
	s.sessions.add(tok, s.signIn(), session{expiry: exp, id: "test-" + tok})
}

// A device paired with its own code needs no web remote, outlives it and the server it
// paired with, and ends by its id, with everyone or with the sign-in, not with a Family
// profile of the same one.
func TestDevicesStayPaired(t *testing.T) {
	acct := Account{UserID: "42", SignIn: "home"}
	store := NewSessions()
	start := func() *Server {
		s := New(Config{Addr: "127.0.0.1:0", SameAccountOnly: true, RequirePairing: true, Sessions: store},
			func() State { return State{} }, func() Account { return acct }, Commands{}, nil)
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	s := start()
	pair := func(code, name string) (string, error) { return NewClient("http://"+s.Addr(), "", "").PairAs(code, name) }
	if _, err := pair("", "x"); err == nil {
		t.Fatal("paired with no code open")
	}
	code := s.DeviceCode()
	if s.WebRemoteEnabled() {
		t.Error("a device's code turned the web remote on")
	}
	tv, err := pair(code, " Living\nroom \x1b[31m TV ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pair(code, "x"); err == nil {
		t.Error("a code paired twice")
	}
	phone, err := pair(s.EnablePairing(), "")
	if err != nil {
		t.Fatal(err)
	}
	opens := func(tok string) bool {
		return serveLAN(s, http.MethodGet, "/status", map[string]string{"X-PurpleDisc-Session": tok}, nil).Code == http.StatusOK
	}
	if !opens(tv) || !opens(phone) {
		t.Fatal("a paired device was refused")
	}
	if l := store.List(); len(l) != 2 || l[0].Name != "Living room [31m TV" || l[0].Remote || l[1].Name != "127.0.0.1" || !l[1].Remote {
		t.Errorf("List = %+v", l)
	}
	s.DisablePairing()
	if !opens(tv) || opens(phone) {
		t.Error("the web remote's end keeps its phone or drops the device")
	}
	s = start()
	acct.UserID = "43" // a Family profile
	if !opens(tv) {
		t.Error("another server or profile dropped the device")
	}
	acct = Account{UserID: "7", SignIn: "guest"}
	if opens(tv) {
		t.Error("another sign-in kept the device")
	}
	if tv, err = pair(s.DeviceCode(), "x"); err != nil || !opens(tv) {
		t.Fatalf("pairing again: %v", err)
	}
	store.Clear()
	if opens(tv) || len(store.List()) != 0 {
		t.Error("Clear kept the device")
	}
}

// A request whose body cannot be sent twice is not sent again without the session.
func TestClientNeverSendsASpentBody(t *testing.T) {
	n := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
	}))
	defer host.Close()
	c := NewClient(host.URL, "", "42")
	c.SetSession("old", nil)
	req, err := c.reqBody(http.MethodPost, "/queue", struct{ io.Reader }{strings.NewReader("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.rawRequest(req); !errors.Is(err, ErrUnauthorized) || n != 1 {
		t.Fatalf("err %v after %d requests, want the refusal after 1", err, n)
	}
}

func TestRequirePairing(t *testing.T) {
	account := map[string]string{"X-PurpleDisc-Account": "42"}
	if rec := serveLAN(hardServer(t, false), http.MethodGet, "/status", account, nil); rec.Code != http.StatusOK {
		t.Fatalf("account id from the LAN, pairing not required = %d, want 200", rec.Code)
	}
	s := hardServer(t, true)
	rec := serveLAN(s, http.MethodGet, "/status", account, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), pairingRequired) {
		t.Fatalf("account id from the LAN, pairing required = %d %s", rec.Code, rec.Body)
	}
	var who Whoami
	if err := json.Unmarshal(serveLAN(s, http.MethodGet, "/whoami", nil, nil).Body.Bytes(), &who); err != nil || who.Auth != "session" {
		t.Fatalf("whoami from the LAN = %+v, %v; want auth session", who, err)
	}
	// This machine keeps the account id, and the setting can be turned off while running.
	c := NewClient("http://"+s.Addr(), "", "42")
	if _, err := c.Status(); err != nil {
		t.Fatalf("account id from this machine: %v", err)
	}
	s.SetRequirePairing(false)
	if rec := serveLAN(s, http.MethodGet, "/status", account, nil); rec.Code != http.StatusOK {
		t.Fatalf("after SetRequirePairing(false) = %d, want 200", rec.Code)
	}
}

// The routes that change settings or the library never open for the account id alone, and
// do for a token, also when the server knows its account.
func TestStrictRoutesRefuseTheAccountID(t *testing.T) {
	post := func(s *Server, h map[string]string) int {
		return serveLAN(s, http.MethodPost, "/settings", h, nil).Code
	}
	if c := post(hardServer(t, false), map[string]string{"X-PurpleDisc-Account": "42"}); c != http.StatusUnauthorized {
		t.Errorf("account id alone = %d, want 401", c)
	}
	s := New(Config{Addr: "127.0.0.1:0", Token: "secret", SameAccountOnly: true},
		func() State { return State{} }, func() Account { return Account{UserID: "42"} }, Commands{}, nil)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if c := post(s, map[string]string{"X-PurpleDisc-Token": "secret"}); c == http.StatusUnauthorized {
		t.Error("the token was refused")
	}
}

func TestClientPairsAndDropsARefusedSession(t *testing.T) {
	s := hardServer(t, true)
	base := "http://" + s.Addr()
	c := NewClient(base, "", "42")
	if _, err := c.Pair("000000x"); err == nil {
		t.Fatal("a wrong code paired")
	}
	tok, err := c.Pair(s.EnablePairing())
	if err != nil || tok == "" {
		t.Fatalf("Pair = %q, %v", tok, err)
	}
	if rec := serveLAN(s, http.MethodGet, "/status", map[string]string{"X-PurpleDisc-Session": tok}, nil); rec.Code != http.StatusOK {
		t.Fatalf("paired session from the LAN = %d, want 200", rec.Code)
	}
	// A session the host no longer knows is dropped, and the request goes again with the
	// account id (accepted here: this machine).
	expired := false
	c.SetSession("gone", func() { expired = true })
	if _, err := c.Status(); err != nil || !expired {
		t.Fatalf("Status with a refused session: err %v, dropped %v", err, expired)
	}
}

func TestClientKeepsCredentialsToItself(t *testing.T) {
	var whoamiHeaders, elsewhere http.Header
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = r.Header.Clone()
	}))
	defer other.Close()
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/whoami" {
			whoamiHeaders = r.Header.Clone()
			_, _ = w.Write([]byte(`{"auth":"account"}`))
			return
		}
		http.Redirect(w, r, other.URL+"/status", http.StatusTemporaryRedirect)
	}))
	defer host.Close()
	c := NewClient(host.URL, "secret", "42")
	c.SetSession("sess", nil)
	if _, err := c.Whoami(); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"X-PurpleDisc-Token", "X-PurpleDisc-Account", "X-PurpleDisc-Session"} {
		if whoamiHeaders.Get(h) != "" {
			t.Errorf("/whoami carried %s", h)
		}
	}
	if _, err := c.Status(); err == nil || elsewhere != nil {
		t.Fatalf("a redirect was followed (err %v, other host reached: %v)", err, elsewhere != nil)
	}
}

func TestNeedsPairing(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusUnauthorized, pairingRequired)
	}))
	defer host.Close()
	c := NewClient(host.URL, "", "42")
	_, err := c.Status()
	if !c.NeedsPairing(err) || !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v; want pairing required", err)
	}
}

func TestEventSubscriberCap(t *testing.T) {
	s, _ := newTestServer(t, Config{}, func() State { return State{} }, Commands{})
	get := func() int {
		t.Helper()
		resp, err := http.Get("http://" + s.Addr() + "/events")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for i := range maxSourceSubscribers {
		if s.subscribeEvents("127.0.0.1") == nil {
			t.Fatalf("stream %d of one address refused", i)
		}
	}
	if c := get(); c != http.StatusServiceUnavailable {
		t.Fatalf("/events past the address's cap = %d, want 503", c)
	}
	for i := maxSourceSubscribers; i < maxEventSubscribers; i++ {
		if s.subscribeEvents(strconv.Itoa(i)) == nil {
			t.Fatalf("stream %d refused: one address took the others' share", i)
		}
	}
	if s.subscribeEvents("another") != nil {
		t.Fatal("a stream past the cap was accepted")
	}
}

func TestRemotePageHeaders(t *testing.T) {
	s := hardServer(t, false)
	resp, err := http.Get("http://" + s.Addr() + "/remote")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'sha256-", "frame-ancestors 'none'", "connect-src 'self'", "font-src 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lacks %q: %s", want, csp)
		}
	}
	if bytes.ContainsRune(remoteHTML, '\r') {
		t.Error("the page has CR line ends: a browser's hash of the script differs from the policy's")
	}
	if strings.Count(string(remoteHTML), "<script") != 1 {
		t.Error("the page has more than the one inline script its policy names")
	}
	if strings.Contains(csp, "unsafe-inline'; script") || resp.Header.Get("X-Frame-Options") != "DENY" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers = %v", resp.Header)
	}
}

func TestPeerArtworkMustBePublic(t *testing.T) {
	for in, want := range map[string]string{
		"https://e-cdns-images.dzcdn.net/images/cover/x/250x250.jpg": "https://e-cdns-images.dzcdn.net/images/cover/x/250x250.jpg",
		"http://192.168.1.1/admin.png":                               "",
		"https://localhost/x.png":                                    "",
		"file:///etc/passwd":                                         "",
		"javascript:alert(1)":                                        "",
	} {
		var tr Track
		b, _ := json.Marshal(map[string]string{"id": "1", "artworkUrl": in})
		if err := json.Unmarshal(b, &tr); err != nil || tr.ArtworkURL != want || tr.ID != "1" {
			t.Errorf("%s -> %q (err %v), want %q", in, tr.ArtworkURL, err, want)
		}
	}
}
