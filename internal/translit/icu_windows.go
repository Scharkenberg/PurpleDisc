package translit

// The ICU that Windows 10 (1903) and later carry as icu.dll.

import (
	"syscall"
	"unsafe"
)

var (
	icuDLL   = syscall.NewLazyDLL("icu.dll")
	icuOpen  = icuDLL.NewProc("utrans_openU")
	icuTrans = icuDLL.NewProc("utrans_transUChars")
)

func init() {
	if icuOpen.Find() != nil || icuTrans.Find() != nil {
		return
	}
	SetBackend(newICU(func(id []uint16) uintptr {
		var status int32
		var perr [128]byte // UParseError
		t, _, _ := icuOpen.Call(uintptr(unsafe.Pointer(&id[0])), uintptr(len(id)), 0, 0, 0, uintptr(unsafe.Pointer(&perr[0])), uintptr(unsafe.Pointer(&status)))
		if status > 0 {
			return 0
		}
		return t
	}, func(t uintptr, buf []uint16, n int32) (int32, int32) {
		var status int32
		limit := n
		icuTrans.Call(t, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&limit)), uintptr(unsafe.Pointer(&status)))
		return n, status
	}))
}
