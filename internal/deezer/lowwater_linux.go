//go:build linux

package deezer

import (
	"crypto/tls"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// lowWaterSocket is the socket under c (TLS unwrapped), nil when there is none.
func lowWaterSocket(c net.Conn) syscall.RawConn {
	if tc, ok := c.(*tls.Conn); ok {
		c = tc.NetConn()
	}
	sc, ok := c.(syscall.Conn)
	if !ok {
		return nil
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return nil
	}
	return rc
}

// setLowWater sets the socket's receive low-water mark (SO_RCVLOWAT) to want bytes, at most a
// quarter of its receive buffer: Linux grows the buffer for a mark above half of it and clamps
// the window to the mark. It returns the mark set, 0 when the system refused.
func setLowWater(rc syscall.RawConn, want int) int {
	set := 0
	_ = rc.Control(func(fd uintptr) {
		if want > 1 {
			buf, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVBUF)
			if err != nil {
				return
			}
			want = min(want, buf/4)
		}
		want = max(want, 1)
		if unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVLOWAT, want) == nil {
			set = want
		}
	})
	return set
}
