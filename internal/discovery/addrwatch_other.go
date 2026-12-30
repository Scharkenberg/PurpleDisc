//go:build !windows && !darwin && !(linux && !android)

package discovery

import "runtime"

// hostNotifiesAddrs: on Android an app may not join the kernel's route notices (Android 11 on
// refuses the bind), so the app passes on its network callback (AddressesChanged) instead.
// Elsewhere here the supervisor falls back to scanning the interfaces.
const hostNotifiesAddrs = runtime.GOOS == "android"

func watchAddrs() (<-chan struct{}, func()) { return nil, func() {} }
