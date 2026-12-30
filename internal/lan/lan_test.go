package lan

import "testing"

func TestLocalHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST.": true, "a.localhost": true, "127.0.0.1": true,
		"[::1]": true, "::ffff:127.0.0.1": true, "fe80::1%eth0": true, "192.168.1.1": true,
		"10.0.0.1": true, "169.254.169.254": true, "100.100.1.1": true, "0.0.0.0": true,
		"239.1.2.3": true, "tv.local": true, "router": true, "nas.lan": true, "2130706433": true,
		"e-cdns-images.dzcdn.net": false, "8.8.8.8": false, "2606:4700::1111": false,
		"local.example.com": false, "": false,
	} {
		if got := LocalHost(host); got != want {
			t.Errorf("LocalHost(%q) = %v, want %v", host, got, want)
		}
	}
}
