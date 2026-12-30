package audio

// silentOutput is an output with no device: nothing is ever read, so the decoded audio
// waits in the ring and the player keeps its state as with a real one.
type silentOutput struct{}

func (silentOutput) start(func(out []byte) int) error { return nil }
func (silentOutput) devices() ([]Device, error)       { return nil, nil }
func (silentOutput) setDevice(string) error           { return nil }
func (silentOutput) currentDevice() string            { return "" }
func (silentOutput) suspend(bool) error               { return nil }
func (silentOutput) setLostHandler(func(string))      {}
func (silentOutput) close()                           {}
func (silentOutput) deviceDown() bool                 { return false }
func (silentOutput) latencyFrames() int               { return 0 }
func (silentOutput) setExclusive(bool) error          { return nil }
func (silentOutput) exclusive() (bool, bool)          { return false, false }
func (silentOutput) release()                         {}
func (silentOutput) pause(bool) bool                  { return false }
func (silentOutput) paused() bool                     { return false }

// NewSilentPlayer is a player without an output device: it fetches, decodes and changes
// state as a real one does, and plays nothing (the engine's tests).
func NewSilentPlayer() *Player {
	p := newPlayer(silentOutput{})
	go p.manage()
	return p
}
