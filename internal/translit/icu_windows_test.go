package translit

import "testing"

func TestWindowsICU(t *testing.T) {
	if icuOpen.Find() != nil {
		t.Skip("no icu.dll")
	}
	got := Lines([]string{"我爱你", "أحبك", "मैं तुमसे प्यार करता हूँ"})
	if got == nil || got[0] != "wǒ ài nǐ" || got[1] == "" || got[2] == "" {
		t.Errorf("got %q", got)
	}
	t.Log(got)
}
