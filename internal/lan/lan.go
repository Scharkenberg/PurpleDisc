// Package lan is the one answer to "is this address on the local network?": what discovery
// replies to, what a redirect may not reach, what the account id may be sent to.
package lan

import (
	"net"
	"strings"
)

// cgnat is the carrier-grade NAT range, which Tailscale gives its devices.
var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// LocalIP reports whether ip is this machine's or on a network that is not public: a
// loopback, private, link-local, carrier-grade NAT, multicast or unspecified address.
func LocalIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() ||
		ip.IsUnspecified() || cgnat.Contains(ip)
}

// LocalHost is LocalIP for a URL's host: also localhost and the names only a local network
// resolves (.local, .lan, .home.arpa, .internal, or one label). A public name is not looked
// up, so one that resolves to a local address is not seen.
func LocalHost(host string) bool {
	host = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(host), "]"), "[")
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	host, _, _ = strings.Cut(host, "%") // an IPv6 zone
	if ip := net.ParseIP(host); ip != nil {
		return LocalIP(ip)
	}
	if host == "" {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".lan", ".home.arpa", ".internal"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return !strings.Contains(host, ".") // "localhost", a machine's name, 2130706433
}
