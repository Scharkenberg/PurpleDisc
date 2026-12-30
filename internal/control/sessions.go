package control

import (
	"crypto/subtle"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Sessions are the devices paired with a host. A host that replaces its Server (another
// address, a changed setting) passes the same Sessions on in Config, so they stay paired.
type Sessions struct {
	mu      sync.Mutex
	byToken map[string]session
	paired  int    // how many ever paired: the order of List
	account string // who they paired with (Account.signIn); another sign-in ends them all
}

// NewSessions returns an empty store.
func NewSessions() *Sessions { return &Sessions{byToken: map[string]session{}} }

// session is one paired device.
type session struct {
	expiry time.Time // zero: until it is ended
	id     string    // its public name, for ending it alone
	device string    // what it calls itself
	remote bool      // paired with the web remote's code: ends with the web remote
	since  time.Time
	n      int // Sessions.paired when it did
}

// PairedDevice is one entry of Sessions.List.
type PairedDevice struct {
	ID     string
	Name   string // as the device named itself, else its address
	Since  time.Time
	Remote bool // a browser on the web remote, or a device that used its code
}

// List returns the paired devices, the first paired first.
func (ss *Sessions) List() []PairedDevice {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.reapLocked()
	all := slices.SortedFunc(maps.Values(ss.byToken), func(a, b session) int { return a.n - b.n })
	out := make([]PairedDevice, 0, len(all))
	for _, se := range all {
		out = append(out, PairedDevice{ID: se.id, Name: se.device, Since: se.since, Remote: se.remote})
	}
	return out
}

// Clear ends every session.
func (ss *Sessions) Clear() { ss.end(func(string, session) bool { return true }) }

// end drops the sessions that match.
func (ss *Sessions) end(match func(token string, se session) bool) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	for tok, se := range ss.byToken {
		if match(tok, se) {
			delete(ss.byToken, tok)
		}
	}
	if len(ss.byToken) == 0 {
		ss.account = ""
	}
}

func (ss *Sessions) add(token, account string, se session) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.checkAccountLocked(account)
	ss.reapLocked()
	ss.paired++
	se.n = ss.paired
	ss.byToken[token] = se
	ss.account = account
}

// valid reports whether token is a session's, while account is signed in. Every stored
// token is compared, each in constant time.
func (ss *Sessions) valid(token, account string) bool {
	if token == "" {
		return false
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.checkAccountLocked(account)
	ss.reapLocked()
	found := false
	for stored := range ss.byToken {
		if subtle.ConstantTimeCompare([]byte(token), []byte(stored)) == 1 {
			found = true
		}
	}
	return found
}

// checkAccountLocked ends the sessions of another sign-in than account ("": not known now).
func (ss *Sessions) checkAccountLocked(account string) {
	if ss.account != "" && account != "" && ss.account != account {
		clear(ss.byToken)
		ss.account = ""
	}
}

func (ss *Sessions) reapLocked() {
	now := time.Now()
	for tok, se := range ss.byToken {
		if !se.expiry.IsZero() && now.After(se.expiry) {
			delete(ss.byToken, tok)
		}
	}
}

// deviceName makes the name a device sent fit to show: one short line, else fallback.
func deviceName(name, fallback string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, name)), " ")
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	if name == "" {
		return fallback
	}
	return name
}
