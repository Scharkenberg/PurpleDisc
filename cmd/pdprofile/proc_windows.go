//go:build pdprofile && windows

package main

import (
	"syscall"
	"time"
	"unsafe"
)

func processCPU() time.Duration {
	h, _ := syscall.GetCurrentProcess()
	var c, e, k, u syscall.Filetime
	syscall.GetProcessTimes(h, &c, &e, &k, &u)
	ft := func(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration((ft(k) + ft(u)) * 100)
}

func privateBytes() uint64 {
	type counters struct {
		cb                                                        uint32
		pageFaults                                                uint32
		peakWorkingSet, workingSet, quotaPeakPaged, quotaPaged    uintptr
		quotaPeakNonPaged, quotaNonPaged, pagefileUsage, peakPage uintptr
		privateUsage                                              uintptr
	}
	var c counters
	c.cb = uint32(unsafe.Sizeof(c))
	h, _ := syscall.GetCurrentProcess()
	syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	return uint64(c.privateUsage)
}
