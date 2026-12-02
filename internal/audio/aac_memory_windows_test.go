//go:build cgo && windows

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
// of a stream's form and 300 seeks in an M4A file leave the process's private memory where it
// was, give or take 4 MB: each replaced decoder was closed.
func TestAACDecoderMemory(t *testing.T) {
	var stream []byte
	for i := range 300 {
		stream = append(stream, makeADTS(3, 2, 3+i%2)...)
	}
	file := m4aFile(makeADTS(200, 2, 4), true)
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	before := privateBytes()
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
	m, err := newM4AStream(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		m.Seek(int64(i%150)*1024*4, io.SeekStart)
		m.Read(buf)
	}
	m.Close()
	if grew := privateBytes() - before; grew > 4<<20 {
		t.Fatalf("private memory grew %d KB over 600 decoder replacements", grew>>10)
	}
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
