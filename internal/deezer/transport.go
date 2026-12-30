package deezer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/lan"
)

// Transport carries every request of the engine to Deezer, so streams reuse the
// connections resolves opened. Timeouts cover dialing, TLS and the response header, not
// the body. Tests swap it with SetTransport.
func Transport() http.RoundTripper { return transport.Load().(roundTripper).RoundTripper }

// SetTransport makes rt the transport of every client made after the call and
// returns the previous one.
func SetTransport(rt http.RoundTripper) http.RoundTripper {
	return transport.Swap(roundTripper{rt}).(roundTripper).RoundTripper
}

// roundTripper gives atomic.Value one concrete type to hold.
type roundTripper struct{ http.RoundTripper }

var transport = func() *atomic.Value {
	var v atomic.Value
	v.Store(roundTripper{&http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           publicDial(net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       idleConnTimeout,
		// An HTTP/2 connection that received nothing for 15 s is pinged and dropped when the
		// ping goes unanswered for 5 s, so one left dead by a sleep does not hang a request.
		// Frames of at most 16 KB (the protocol's default; Go asks for up to 1 MB): a frame read
		// in part is held above the socket, and a stream's low-water mark stays a known slack
		// under what its body owes (lowwater.go).
		HTTP2: &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 5 * time.Second, MaxReadFrameSize: 16 << 10},
	}})
	return &v
}()

// publicDial is d.DialContext, but an internet name that resolves to this machine is refused:
// whoever owns the name could have the engine ask a service here. An address or a local name
// (lan.LocalHost) goes where it says, and a name may lead to the home network (a NAS, a proxy).
func publicDial(d net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	guarded := d
	guarded.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, _ := net.SplitHostPort(address)
		host, _, _ = strings.Cut(host, "%") // an IPv6 zone
		if ip := net.ParseIP(host); ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
			return fmt.Errorf("a public name that leads to %s is refused", address)
		}
		return nil
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, err := net.SplitHostPort(addr); err == nil && (net.ParseIP(host) != nil || lan.LocalHost(host)) {
			return d.DialContext(ctx, network, addr)
		}
		return guarded.DialContext(ctx, network, addr)
	}
}

// idleConnTimeout is how long an unused connection stays open for the next request. Phones
// close it before its first HTTP/2 ping (15 s): every ping wakes the cellular radio for
// seconds, and in the background requests come minutes apart, so a kept connection only
// costs pings.
var idleConnTimeout = func() time.Duration {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return 12 * time.Second
	}
	return 90 * time.Second
}()

// HTTPClient returns a client on Transport; timeout bounds each whole request
// (0: none, for streams and downloads of any length).
func HTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Transport: Transport(), Timeout: timeout, CheckRedirect: PublicRedirect}
}

// PublicRedirect is the CheckRedirect of every request to an address the engine was
// handed (a cover, a stream, a station): at most ten hops, http or https only, and never
// from the internet to a local address, where a reply could reach a router or a service
// of this machine. A request that began on a local address may stay there.
func PublicRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("redirect to %s:// refused", req.URL.Scheme)
	}
	if lan.LocalHost(req.URL.Hostname()) && !lan.LocalHost(via[0].URL.Hostname()) {
		return fmt.Errorf("redirect to the local address %s refused", req.URL.Host)
	}
	return nil
}

// HTTPSRedirect is PublicRedirect for the requests that carry the session: a hop off
// https is refused too.
func HTTPSRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" && via[0].URL.Scheme == "https" {
		return fmt.Errorf("redirect off https to %s refused", req.URL.Host)
	}
	return PublicRedirect(req, via)
}

// maxBody is the largest reply read into memory. The largest real ones (a library's favorites, a
// cover) are a few MB; anything past this is not one, and a phone would run out of memory on it.
const maxBody = 64 << 20

// readBody reads a reply whole, or fails past maxBody.
func readBody(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err == nil && len(b) > maxBody {
		return nil, errors.New("deezer: the reply is too large")
	}
	return b, err
}
