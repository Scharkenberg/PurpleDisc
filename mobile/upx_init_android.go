//go:build android

package pdmobile

// The library's DT_INIT entry, for packers: UPX packs a shared library only through DT_INIT,
// and Go's c-shared output (libgojni.so) has none, as bionic has no crti _init. env.ps1 links
// with -Wl,-init=pd_upx_init; the function does nothing (Go starts through .init_array).

/*
void pd_upx_init(void) {}
*/
import "C"
