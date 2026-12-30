//go:build darwin && cgo

package translit

// Apple's ICU, through CFStringTransform, which takes the same transform ids.

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>

// pd_transform spells text[:n] by transform id into out[:cap]: the new length, -1 when it
// failed, or the needed length past cap.
static CFIndex pd_transform(const UniChar *text, CFIndex n, const UniChar *id, CFIndex idn, UniChar *out, CFIndex cap) {
	CFMutableStringRef s = CFStringCreateMutable(NULL, 0);
	if (s == NULL)
		return -1;
	CFStringAppendCharacters(s, text, n);
	CFStringRef tid = CFStringCreateWithCharacters(NULL, id, idn);
	Boolean ok = tid != NULL && CFStringTransform(s, NULL, tid, false);
	if (tid != NULL)
		CFRelease(tid);
	CFIndex len = CFStringGetLength(s);
	if (ok && len <= cap)
		CFStringGetCharacters(s, CFRangeMake(0, len), out);
	CFRelease(s);
	return ok ? len : -1;
}
*/
import "C"

import (
	"unicode/utf16"
	"unsafe"
)

func init() {
	SetBackend(func(text, id string) string {
		src := utf16.Encode([]rune(text))
		tid := utf16.Encode([]rune(id))
		if len(src) == 0 {
			return ""
		}
		buf := make([]uint16, 4*len(src)+16)
		for range 2 {
			n := int(C.pd_transform((*C.UniChar)(unsafe.Pointer(&src[0])), C.CFIndex(len(src)), (*C.UniChar)(unsafe.Pointer(&tid[0])), C.CFIndex(len(tid)), (*C.UniChar)(unsafe.Pointer(&buf[0])), C.CFIndex(len(buf))))
			if n < 0 {
				return ""
			}
			if n <= len(buf) {
				return string(utf16.Decode(buf[:n]))
			}
			buf = make([]uint16, n)
		}
		return ""
	})
}
