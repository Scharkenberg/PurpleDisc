package audio

import "testing"

// downOutput is an output let go (a pause on Android, a call): its device is down.
type downOutput struct {
	mockOutput
	opened int
}

func (d *downOutput) deviceDown() bool          { return true }
func (d *downOutput) setDevice(id string) error { d.opened++; return nil }

// A route change while the device was let go opens nothing: the resume opens it, on the route of
// then; opening it now would play over a call and keep a stream through the pause.
func TestReopenOutputLeavesDeviceDown(t *testing.T) {
	out := &downOutput{}
	p := newPlayer(out)
	if err := p.ReopenOutput(); err != nil || out.opened != 0 {
		t.Fatalf("ReopenOutput while down: %v, opened %d times; want none", err, out.opened)
	}
}
