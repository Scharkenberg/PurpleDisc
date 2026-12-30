package engine

import "sync/atomic"

// privateOn is the private session: off at every start and at sign-out. While it is on, the
// listen to Deezer, the history record, the stored search query, the scrobble and Discord's
// presence are not written; everything else is unchanged.
var privateOn atomic.Bool

// SetPrivate turns the private session on or off.
func SetPrivate(on bool) {
	privateOn.Store(on)
	notifyControlState()
	select {
	case discordWake <- struct{}{}: // the presence clears at once
	default:
	}
}

// Private reports whether the private session is on.
func Private() bool { return privateOn.Load() }
