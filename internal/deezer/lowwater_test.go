package deezer

import (
	"bytes"
	"io"
	"syscall"
	"testing"
)

// fakeRaw stands in for a socket.
type fakeRaw struct{ syscall.RawConn }

func TestLowWaterMarksBetweenHeadAndTail(t *testing.T) {
	var marks []int // the mark set before each read, 0 when unchanged
	cur := 1
	prev := setMark
	setMark = func(_ syscall.RawConn, want int) int { cur = want; return want }
	defer func() { setMark = prev }()

	const size = 3 << 20
	data := bytes.Repeat([]byte{1, 2, 3, 4}, size/4)
	body, off := lowWaterOn(bytes.NewReader(data), fakeRaw{}, size)
	if _, ok := body.(*lowWaterBody); !ok {
		t.Fatal("a 3 MB body is not batched")
	}
	var got bytes.Buffer
	buf := make([]byte, 16<<10)
	for {
		before := cur
		n, err := body.Read(buf)
		got.Write(buf[:n])
		at := int64(got.Len() - n) // read before this call
		switch {
		case at < lowWaterHead && cur != 1:
			t.Fatalf("at %d (head) the mark is %d", at, cur)
		case cur != 1 && int64(cur) > size-at-lowWaterSlack:
			t.Fatalf("at %d the mark %d is not %d under the %d owed", at, cur, lowWaterSlack, size-at)
		case at >= lowWaterHead && size-at-lowWaterSlack >= lowWaterBatch && cur != lowWaterBatch:
			t.Fatalf("at %d (middle) the mark is %d", at, cur)
		}
		if cur != before {
			marks = append(marks, cur)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	off()
	if !bytes.Equal(got.Bytes(), data) {
		t.Fatal("the body changed")
	}
	// The batch, then smaller marks toward the end, then one byte.
	if len(marks) < 3 || marks[0] != lowWaterBatch || marks[len(marks)-1] != 1 {
		t.Fatalf("marks %v, want %d, a taper, 1", marks, lowWaterBatch)
	}
	for i := 1; i < len(marks); i++ {
		if marks[i] >= marks[i-1] {
			t.Fatalf("marks %v grow at %d", marks, i)
		}
	}
	if m := marks[len(marks)-2]; m < lowWaterMin {
		t.Fatalf("a mark of %d, under %d", m, lowWaterMin)
	}
}

func TestLowWaterSmallOrUnknownBodyUntouched(t *testing.T) {
	r := bytes.NewReader(nil)
	for _, size := range []int64{-1, 0, lowWaterHead + lowWaterSlack} {
		if body, _ := lowWaterOn(r, fakeRaw{}, size); body != io.Reader(r) {
			t.Fatalf("size %d: wrapped", size)
		}
	}
	if body, _ := lowWaterOn(r, nil, 10<<20); body != io.Reader(r) {
		t.Fatal("no socket: wrapped")
	}
}

func TestLowWaterRefusedStopsMarking(t *testing.T) {
	calls := 0
	prev := setMark
	setMark = func(_ syscall.RawConn, want int) int {
		calls++
		if want > 1 {
			return 0
		}
		return 1
	}
	defer func() { setMark = prev }()
	body, off := lowWaterOn(bytes.NewReader(make([]byte, 4<<20)), fakeRaw{}, 4<<20)
	if _, err := io.Copy(io.Discard, body); err != nil {
		t.Fatal(err)
	}
	off()
	if calls != 2 { // the refused mark, and setting it back
		t.Fatalf("%d calls, want 2", calls)
	}
}
