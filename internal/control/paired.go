package control

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// peerSessionsFile maps a host's host:port to the session it issued this controller. A
// session ends with the host's process at the latest, so a stale one is normal.
const peerSessionsFile = "peer-sessions.json"

var peerMu sync.Mutex // one read-modify-write of the file at a time

// PeerClient returns a client for the Connect host at addr ("host", "host:port" or a
// URL). It sends the session of an earlier PairPeer, if any, next to token and account,
// and forgets one the host no longer accepts.
func PeerClient(addr, token, account string) *Client {
	base, hp := config.NormalizePeer(addr)
	c := NewClient(base, token, account)
	peerMu.Lock()
	s := loadPeerSessions()[hp]
	peerMu.Unlock()
	if s != "" {
		c.SetSession(s, func() { forgetPeer(hp, s) })
	}
	return c
}

// PairPeer trades the 6-digit code shown on the host at addr for a session and keeps it
// for PeerClient; device is the name the host lists this one under.
func PairPeer(addr, code, device string) error {
	base, hp := config.NormalizePeer(addr)
	if hp == "" {
		return errors.New("no device address")
	}
	s, err := NewClient(base, "", "").PairAs(code, device)
	if err != nil {
		return err
	}
	peerMu.Lock()
	defer peerMu.Unlock()
	all := loadPeerSessions()
	all[hp] = s
	return savePeerSessions(all)
}

// ForgetPeers drops every kept session: at sign-out.
func ForgetPeers() {
	peerMu.Lock()
	defer peerMu.Unlock()
	if len(loadPeerSessions()) > 0 {
		_ = savePeerSessions(map[string]string{})
	}
}

// forgetPeer drops hp's session s, unless pairing replaced it meanwhile.
func forgetPeer(hp, s string) {
	peerMu.Lock()
	defer peerMu.Unlock()
	if all := loadPeerSessions(); all[hp] == s {
		delete(all, hp)
		_ = savePeerSessions(all)
	}
}

// loadPeerSessions reads the kept sessions; a missing or damaged file is none.
func loadPeerSessions() map[string]string {
	all := map[string]string{}
	dir, err := config.Dir()
	if err != nil {
		return all
	}
	b, err := os.ReadFile(filepath.Join(dir, peerSessionsFile))
	if err != nil || json.Unmarshal(b, &all) != nil || all == nil {
		return map[string]string{}
	}
	return all
}

func savePeerSessions(all map[string]string) error {
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return config.WriteFile(peerSessionsFile, string(b))
}
