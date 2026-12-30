//go:build cgo && windows && !race

package audio

import (
	"bytes"
	"io"
	"runtime"
	"runtime/debug"
	"syscall"
	"testing"
	"unsafe"
)

// FAAD2's state is C memory the Go heap does not see, so a decoder left to the collector is
// held until a collection the Go heap may never call for. With the collector off, 300 changes
// of a stream's form (each a new decoder) and 300 M4A streams opened and closed leave the
// process's private memory where it was, give or take 4 MB: each decoder was closed. Not in a race
// build: the detector's own memory grows with every Go allocation; robust_test.go counts the
// decoders left open there.
func TestAACDecoderMemory(t *testing.T) {
	var stream []byte
	for i := range 300 {
		stream = append(stream, makeADTS(3, 2, 3+i%2)...)
	}
	file := m4aFile(makeADTS(200, 2, 4), true)
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	before := cBytes()
	buf := make([]byte, 4096)
	s, err := newAACStream(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := s.Read(buf); err != nil && err != errFormatChange {
			break
		}
	}
	for range 300 { // a seek reuses its decoder: opening and closing is what makes new ones
		m, err := newM4AStream(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Read(buf); err != nil && err != io.EOF {
			t.Fatal(err)
		}
		m.Close()
	}
	if grew := cBytes() - before; grew > 4<<20 {
		t.Fatalf("private memory grew %d KB over 600 decoders", grew>>10)
	}
}

// cBytes is the process's private memory less what the Go runtime took from the system: the
// C side (with the collector off, every Go allocation stays in the Go part).
func cBytes() int64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return privateBytes() - int64(ms.Sys)
}

func privateBytes() int64 {
	type counters struct {
		cb                                                        uint32
		pageFaults                                                uint32
		peakWorkingSet, workingSet, quotaPeakPaged, quotaPaged    uintptr
		quotaPeakNonPaged, quotaNonPaged, pagefileUsage, peakPage uintptr
		privateUsage                                              uintptr
	}
	var c counters
	c.cb = uint32(unsafe.Sizeof(c))
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")
	h, _ := syscall.GetCurrentProcess()
	proc.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	return int64(c.privateUsage)
}
