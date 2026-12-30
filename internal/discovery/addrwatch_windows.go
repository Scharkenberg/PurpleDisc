package discovery

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The system's notice of an IPv4 address change (NotifyUnicastIpAddressChange). Its callback
// is made once (a callback slot is never freed) and wakes whichever supervisor watches.
var (
	winAddrOnce sync.Once
	winAddrCB   uintptr
	winAddrMu   sync.Mutex
	winAddrCh   chan struct{}
)

const hostNotifiesAddrs = false

func watchAddrs() (<-chan struct{}, func()) {
	winAddrOnce.Do(func() {
		winAddrCB = windows.NewCallback(func(_, _, _ uintptr) uintptr {
			winAddrMu.Lock()
			ch := winAddrCh
			winAddrMu.Unlock()
			if ch != nil {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
			return 0
		})
	})
	ch := make(chan struct{}, 1)
	winAddrMu.Lock()
	winAddrCh = ch
	winAddrMu.Unlock()
	var h windows.Handle
	if err := windows.NotifyUnicastIpAddressChange(windows.AF_INET, winAddrCB, unsafe.Pointer(nil), false, &h); err != nil {
		winAddrMu.Lock()
		winAddrCh = nil
		winAddrMu.Unlock()
		return nil, func() {}
	}
	return ch, func() {
		_ = windows.CancelMibChangeNotify2(h)
		winAddrMu.Lock()
		if winAddrCh == ch {
			winAddrCh = nil
		}
		winAddrMu.Unlock()
	}
}
