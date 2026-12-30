package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// moreServer is a server with every More callback, recording what reached the host.
func moreServer(cfg Config) (*Server, *[]string) {
	var reached []string
	s := New(cfg,
		func() State { return State{} },
		func() Account { return Account{UserID: "42", Name: "Account Name"} },
		Commands{}, nil)
	s.SetMore(More{
		Settings: func() map[string]any { return map[string]any{"gapless": true} },
		SetSetting: func(k string, v json.RawMessage) error {
			reached = append(reached, "set:"+k)
			return nil
		},
		CheckSetting: func(k string, v json.RawMessage) error {
			if k != "gapless" && k != "private" {
				return errors.New("unknown setting")
			}
			return nil
		},
		Find:        func(kind, q string) (any, error) { return []string{}, nil },
		Stations:    func() (any, error) { return []string{}, nil },
		Lyrics:      func(id string) (any, error) { return map[string]string{}, nil },
		TrackAction: func(a, id, arg string) error { reached = append(reached, a+":"+arg); return nil },
		SaveQueue:   func(title string) (string, error) { reached = append(reached, "save:"+title); return "7", nil },
		Problems: func(string) any {
			return []struct {
				Code  string `json:"code"`
				Label string `json:"label"`
			}{{"wrong_lyrics", "Wrong lyrics"}}
		},
	})
	return s, &reached
}

// serveFrom serves one request from addr (host:port of the caller).
func serveFrom(s *Server, addr, method, path string, headers map[string]string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://192.168.1.5:7654"+path, bytes.NewReader(body))
	req.RemoteAddr = addr
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	s.handler().ServeHTTP(rr, req)
	return rr
}

// Every new route needs authentication before any work, on the LAN.
func TestMoreRoutesNeedAuth(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/settings"}, {http.MethodPost, "/settings"}, {http.MethodGet, "/find?kind=top&q=a"},
		{http.MethodGet, "/stations"}, {http.MethodGet, "/lyrics"}, {http.MethodGet, "/problems"},
		{http.MethodPost, "/track/action?do=dontRecommend&id=5"}, {http.MethodPost, "/queue/save?title=x"},
	} {
		if c := serveLAN(s, r.method, r.path, nil, []byte(`{"gapless":false}`)).Code; c != http.StatusUnauthorized {
			t.Errorf("%s %s without a token = %d, want 401", r.method, r.path, c)
		}
		if c := serveLAN(s, r.method, r.path, map[string]string{"X-PurpleDisc-Token": "wrong"}, []byte(`{"gapless":false}`)).Code; c != http.StatusUnauthorized {
			t.Errorf("%s %s with a wrong token = %d, want 401", r.method, r.path, c)
		}
	}
	if len(*reached) != 0 {
		t.Fatalf("the host was reached without authentication: %v", *reached)
	}
}

// Routes that change state take POST only; reads take GET only.
func TestMoreRoutesMethod(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	h := map[string]string{"X-PurpleDisc-Token": "secret"}
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/track/action?do=dontRecommend&id=5"}, {http.MethodGet, "/queue/save?title=x"},
		{http.MethodPut, "/settings"}, {http.MethodDelete, "/settings"}, {http.MethodPost, "/stations"},
		{http.MethodPost, "/problems"}, {http.MethodPost, "/find?kind=top&q=a"}, {http.MethodPost, "/lyrics"},
	} {
		if c := serveLAN(s, r.method, r.path, h, nil).Code; c != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", r.method, r.path, c)
		}
	}
	if len(*reached) != 0 {
		t.Fatalf("a wrong method reached the host: %v", *reached)
	}
}

// The settings body is capped: a body past the cap is refused and nothing is set.
func TestMoreSettingsBodyCap(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	big := []byte(`{"gapless":true,"pad":"` + strings.Repeat("x", 8192) + `"}`)
	if c := serveLAN(s, http.MethodPost, "/settings", map[string]string{"X-PurpleDisc-Token": "secret"}, big).Code; c != http.StatusBadRequest {
		t.Fatalf("an 8 KB body = %d, want 400", c)
	}
	if len(*reached) != 0 {
		t.Fatalf("an oversized body reached the host: %v", *reached)
	}
}

// Values are checked before the host: a playlist id, a problem the report knows, a title's length.
func TestMoreValuesValidated(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	h := map[string]string{"X-PurpleDisc-Token": "secret"}
	for _, p := range []string{
		"/track/action?do=addToPlaylist&id=5&arg=abc",
		"/track/action?do=addToPlaylist&id=5&arg=0",
		"/track/action?do=report&id=5&arg=made_up",
		"/track/action?do=bogus&id=5",
		"/track/action?do=dontRecommend&id=x5",
		"/queue/save?title=" + strings.Repeat("a", 201),
		"/queue/save?title=%20",
	} {
		if c := serveLAN(s, http.MethodPost, p, h, nil).Code; c != http.StatusBadRequest {
			t.Errorf("POST %s = %d, want 400", p[:min(len(p), 60)], c)
		}
	}
	if len(*reached) != 0 {
		t.Fatalf("bad values reached the host: %v", *reached)
	}
	if c := serveLAN(s, http.MethodPost, "/track/action?do=report&id=5&arg=wrong_lyrics", h, nil).Code; c != http.StatusOK {
		t.Fatalf("a known problem = %d, want 200", c)
	}
	if c := serveLAN(s, http.MethodPost, "/queue/save?title="+strings.Repeat("a", 200), h, nil).Code; c != http.StatusOK {
		t.Fatalf("a 200-character title = %d, want 200", c)
	}
}

// A browser page on another origin cannot drive the routes that change state.
func TestMoreRoutesRefuseCrossOrigin(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	h := map[string]string{"X-PurpleDisc-Token": "secret", "Origin": "https://evil.example"}
	for _, p := range []string{"/settings", "/track/action?do=dontRecommend&id=5", "/queue/save?title=x"} {
		if c := serveLAN(s, http.MethodPost, p, h, []byte(`{"gapless":false}`)).Code; c != http.StatusForbidden {
			t.Errorf("cross-origin POST %s = %d, want 403", p, c)
		}
	}
	if len(*reached) != 0 {
		t.Fatalf("a cross-origin request reached the host: %v", *reached)
	}
}

// Same-account mode trusts the account id, which is public: from the LAN it reads, but changes
// settings or the library only with a paired session; this machine may change them.
func TestMoreSameAccountChangesNeedPairingOffMachine(t *testing.T) {
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", SameAccountOnly: true})
	h := map[string]string{"X-PurpleDisc-Account": "42"}
	if c := serveLAN(s, http.MethodGet, "/settings", h, nil).Code; c != http.StatusOK {
		t.Fatalf("same-account read from the LAN = %d, want 200", c)
	}
	for _, p := range []string{"/settings", "/track/action?do=dontRecommend&id=5", "/queue/save?title=x"} {
		if c := serveLAN(s, http.MethodPost, p, h, []byte(`{"gapless":false}`)).Code; c != http.StatusUnauthorized {
			t.Errorf("same-account POST %s from the LAN = %d, want 401", p, c)
		}
	}
	if len(*reached) != 0 {
		t.Fatalf("a LAN caller with only the account id changed state: %v", *reached)
	}
	if c := serveFrom(s, "127.0.0.1:5555", http.MethodPost, "/settings", h, []byte(`{"gapless":false}`)).Code; c != http.StatusOK {
		t.Fatalf("same-account POST /settings from this machine = %d, want 200", c)
	}
}

// No reply of these routes carries the token or the account's name.
func TestMoreRepliesKeepSecrets(t *testing.T) {
	s, _ := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	for _, h := range []map[string]string{nil, {"X-PurpleDisc-Token": "wrong"}, {"X-PurpleDisc-Token": "secret"}} {
		for _, r := range []struct{ method, path string }{
			{http.MethodGet, "/settings"}, {http.MethodPost, "/settings"}, {http.MethodGet, "/problems"},
			{http.MethodPost, "/track/action?do=report&id=5&arg=nope"}, {http.MethodPost, "/queue/save?title=x"},
		} {
			body := serveLAN(s, r.method, r.path, h, []byte(`{"gapless":true}`)).Body.String()
			if strings.Contains(body, "secret") || strings.Contains(body, "Account Name") {
				t.Errorf("%s %s replied with a secret: %s", r.method, r.path, body)
			}
		}
	}
}

// One bad key applies nothing, whatever order the map gives the keys.
func TestMoreSettingsAllOrNothing(t *testing.T) {
	for i := 0; i < 20; i++ {
		s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
		body := []byte(`{"gapless":true,"bogus":1,"private":true}`)
		if c := serveLAN(s, http.MethodPost, "/settings", map[string]string{"X-PurpleDisc-Token": "secret"}, body).Code; c != http.StatusBadRequest {
			t.Fatalf("a bad key among good ones = %d, want 400", c)
		}
		if len(*reached) != 0 {
			t.Fatalf("run %d: keys applied beside a bad one: %v", i, *reached)
		}
	}
	s, reached := moreServer(Config{Addr: "0.0.0.0:0", Token: "secret"})
	if c := serveLAN(s, http.MethodPost, "/settings", map[string]string{"X-PurpleDisc-Token": "secret"}, []byte(`{"private":true,"gapless":true}`)).Code; c != http.StatusOK {
		t.Fatalf("two good keys = %d, want 200", c)
	}
	if strings.Join(*reached, ",") != "set:gapless,set:private" {
		t.Fatalf("applied %v, want both in name order", *reached)
	}
}

// A host failure (Deezer unreachable, a refusal) is a 502, as on the GET routes, not a 409.
func TestMoreHostErrorsAreBadGateway(t *testing.T) {
	s := New(Config{Addr: "0.0.0.0:0", Token: "secret"}, func() State { return State{} }, nil, Commands{}, nil)
	s.SetMore(More{
		TrackAction: func(a, id, arg string) error { return errors.New("network down") },
		SaveQueue:   func(string) (string, error) { return "", errors.New("network down") },
	})
	h := map[string]string{"X-PurpleDisc-Token": "secret"}
	for _, p := range []string{"/track/action?do=dontRecommend&id=5", "/queue/save?title=x"} {
		if c := serveLAN(s, http.MethodPost, p, h, nil).Code; c != http.StatusBadGateway {
			t.Errorf("POST %s with the host failing = %d, want 502", p, c)
		}
	}
}
