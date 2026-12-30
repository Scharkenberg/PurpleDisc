package deezer

import (
	"context"
	"net"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// loopbackDNS answers every A question with ip, on loopback.
func loopbackDNS(t *testing.T, ip [4]byte) *net.Resolver {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(buf[:n]) != nil || len(m.Questions) != 1 {
				continue
			}
			q := m.Questions[0]
			m.Response, m.Additionals = true, nil
			if q.Type == dnsmessage.TypeA {
				m.Answers = []dnsmessage.Resource{{
					Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1},
					Body:   &dnsmessage.AResource{A: ip},
				}}
			}
			if b, err := m.Pack(); err == nil {
				_, _ = pc.WriteTo(b, from)
			}
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "udp", pc.LocalAddr().String())
	}}
}

// A public name that leads to this machine is refused; the same service by a local name or
// its address is reached.
func TestPublicNameNeverReachesThisMachine(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	dial := publicDial(net.Dialer{Resolver: loopbackDNS(t, [4]byte{127, 0, 0, 1})})
	for host, ok := range map[string]bool{"evil.example": false, "nas.lan": true, "127.0.0.1": true} {
		c, err := dial(t.Context(), "tcp", net.JoinHostPort(host, port))
		if (err == nil) != ok || !ok && !strings.Contains(err.Error(), "public name") {
			t.Errorf("dial %s: %v, want reached %v", host, err, ok)
		}
		if c != nil {
			_ = c.Close()
		}
	}
}
