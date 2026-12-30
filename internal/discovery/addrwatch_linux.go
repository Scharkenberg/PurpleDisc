//go:build linux && !android

package discovery

import (
	"os"

	"golang.org/x/sys/unix"
)

const hostNotifiesAddrs = false

// watchAddrs follows the kernel's notices of IPv4 address and link changes (a route netlink
// socket joined to their groups); a read blocks in the runtime's poller until one comes.
func watchAddrs() (<-chan struct{}, func()) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, unix.NETLINK_ROUTE)
	if err != nil {
		return nil, func() {}
	}
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: unix.RTMGRP_IPV4_IFADDR | unix.RTMGRP_LINK}); err != nil {
		_ = unix.Close(fd)
		return nil, func() {}
	}
	return readNotices(os.NewFile(uintptr(fd), "netlink"))
}

// readNotices turns each message read from f into a notice until f is closed.
func readNotices(f *os.File) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	go func() {
		buf := make([]byte, 8192)
		for {
			if _, err := f.Read(buf); err != nil {
				return
			}
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()
	return ch, func() { _ = f.Close() }
}
