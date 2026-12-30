//go:build windows || (linux && cgo && !android)

package translit

import (
	"sync"
	"unicode/utf16"
)

// newICU is a backend over ICU's utrans calls: open makes a transliterator from an id (0 when
// it cannot), trans transforms buf[:n] in place and answers the new length and ICU's status.
// One transliterator per id is kept; ICU's are not safe to share between threads, so calls
// take turns.
func newICU(open func(id []uint16) uintptr, trans func(t uintptr, buf []uint16, n int32) (int32, int32)) func(string, string) string {
	var mu sync.Mutex
	kept := map[string]uintptr{}
	return func(text, id string) string {
		mu.Lock()
		defer mu.Unlock()
		t, ok := kept[id]
		if !ok {
			t = open(utf16.Encode([]rune(id)))
			kept[id] = t
		}
		if t == 0 || text == "" {
			return ""
		}
		src := utf16.Encode([]rune(text))
		for size := 4*len(src) + 16; size <= 64*len(src)+64; size *= 4 {
			buf := make([]uint16, size)
			copy(buf, src)
			n, status := trans(t, buf, int32(len(src)))
			if status == 15 { // U_BUFFER_OVERFLOW_ERROR
				continue
			}
			if status > 0 || n < 0 || int(n) > len(buf) {
				return ""
			}
			return string(utf16.Decode(buf[:n]))
		}
		return ""
	}
}
