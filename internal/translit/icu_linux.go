//go:build linux && cgo && !android

package translit

// The system's libicu, opened at run time: the app runs without it, and its symbols carry the
// ICU version (utrans_openU_76), which is found by trying the versions in turn.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

typedef void *(*pd_open_t)(const uint16_t *, int32_t, int, const uint16_t *, int32_t, void *, int *);
typedef void (*pd_trans_t)(void *, uint16_t *, int32_t *, int32_t, int32_t, int32_t *, int *);

static pd_open_t pd_open;
static pd_trans_t pd_trans;

static int pd_icu_load(void) {
	char name[64], sym[64];
	void *h = NULL;
	int v;
	for (v = 99; v >= 50; v--) {
		snprintf(name, sizeof name, "libicui18n.so.%d", v);
		if ((h = dlopen(name, RTLD_NOW | RTLD_LOCAL)) != NULL)
			break;
	}
	if (h == NULL) {
		if ((h = dlopen("libicui18n.so", RTLD_NOW | RTLD_LOCAL)) == NULL)
			return 0;
		v = 0;
	}
	if (v > 0) {
		snprintf(sym, sizeof sym, "utrans_openU_%d", v);
		pd_open = (pd_open_t)dlsym(h, sym);
		snprintf(sym, sizeof sym, "utrans_transUChars_%d", v);
		pd_trans = (pd_trans_t)dlsym(h, sym);
	}
	if (pd_open == NULL || pd_trans == NULL) {
		pd_open = (pd_open_t)dlsym(h, "utrans_openU");
		pd_trans = (pd_trans_t)dlsym(h, "utrans_transUChars");
	}
	return pd_open != NULL && pd_trans != NULL;
}

static uintptr_t pd_icu_open(const uint16_t *id, int32_t n) {
	char perr[128]; // UParseError
	int status = 0;
	void *t = pd_open(id, n, 0, NULL, 0, perr, &status);
	return status > 0 ? 0 : (uintptr_t)t;
}

static int32_t pd_icu_trans(uintptr_t t, uint16_t *buf, int32_t n, int32_t cap, int *status) {
	int32_t limit = n;
	*status = 0;
	pd_trans((void *)t, buf, &n, cap, 0, &limit, status);
	return n;
}
*/
import "C"

import "unsafe"

func init() {
	if C.pd_icu_load() == 0 {
		return
	}
	SetBackend(newICU(func(id []uint16) uintptr {
		return uintptr(C.pd_icu_open((*C.uint16_t)(unsafe.Pointer(&id[0])), C.int32_t(len(id))))
	}, func(t uintptr, buf []uint16, n int32) (int32, int32) {
		var status C.int
		m := C.pd_icu_trans(C.uintptr_t(t), (*C.uint16_t)(unsafe.Pointer(&buf[0])), C.int32_t(n), C.int32_t(len(buf)), &status)
		return int32(m), int32(status)
	}))
}
