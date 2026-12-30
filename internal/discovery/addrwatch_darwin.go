package discovery

import (
	"os"

	"golang.org/x/sys/unix"
)

const hostNotifiesAddrs = false

// watchAddrs follows the routing socket's address and interface messages (macOS, iOS); a read
// blocks in the runtime's poller until one comes. Route changes on it are not notices.
func watchAddrs() (<-chan struct{}, func()) {
	fd, err := unix.Socket(unix.AF_ROUTE, unix.SOCK_RAW, unix.AF_UNSPEC)
	if err != nil {
		return nil, func() {}
	}
	unix.CloseOnExec(fd)
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, func() {}
	}
	f := os.NewFile(uintptr(fd), "route")
	ch := make(chan struct{}, 1)
	go func() {
		buf := make([]byte, 2048)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			// rt_msghdr: length (2), version (1), type (1).
			if n < 4 {
				continue
			}
			switch buf[3] {
			case unix.RTM_NEWADDR, unix.RTM_DELADDR, unix.RTM_IFINFO:
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch, func() { _ = f.Close() }
}
