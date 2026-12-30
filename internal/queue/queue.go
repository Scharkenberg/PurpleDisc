// Package queue is the playback queue model shared by the TUI and the C API
// (via corelib), so shuffle/repeat/prev-history behavior is defined once.
package queue

import (
	"math/rand"
	"slices"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// Repeat is the loop mode.
type Repeat int

const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

func (r Repeat) String() string {
	switch r {
	case RepeatAll:
		return "all"
	case RepeatOne:
		return "one"
	default:
		return "off"
	}
}

// SearchPick is what a track played from a list of n results (at index) leaves in the queue,
// by the "after a track from search" setting (playback.json's afterSearch): rows from..to,
// and whether its song radio follows it. "none" keeps the track alone, "radio" the track with
// its radio after it, anything else (the default, "results") the whole list.
func SearchPick(mode string, index, n int) (from, to int, radio bool) {
	switch mode {
	case "none":
		return index, index + 1, false
	case "radio":
		return index, index + 1, true
	}
	return 0, n, false
}

// maxHistory bounds the visited-index history so an endless shuffle+RepeatAll
// session can't grow it without limit.
const maxHistory = 500

// Queue holds an ordered track list plus a cursor, shuffle/repeat state and a
// visited-index history (so Prev under shuffle retraces the real path). The zero
// value is a valid empty queue. Not safe for concurrent use; callers serialize.
type Queue struct {
	tracks  []deezer.Track
	index   int
	repeat  Repeat
	shuffle bool
	history []int

	// version increments on every change of the track list (Set, Append, Remove, Move,
	// InsertAfterCurrent) but not on cursor moves, so callers rebuild derived snapshots
	// only when it changes.
	version uint64

	// order is a shuffled permutation of track indices and pos the current track's place
	// in it, so shuffle plays every track once per cycle. Kept only while shuffle is on;
	// order[pos] == index.
	order []int
	pos   int
	// placing is set from Set to the first AlignIndex: a host that sets its list and then the row
	// it starts means one play, so that row leads the shuffled cycle.
	placing bool

	// ahead counts the rows a user placed right after the current one (Play next, Add to
	// queue): they play next in the order placed, and Add to queue goes after them. Playing on
	// into them uses them up; any other cursor move ends the run.
	ahead int

	// intn is rand.Intn by default; tests override for determinism.
	intn func(n int) int

	// Recent returns the ids of the tracks played in the last hour: a new shuffle cycle plays
	// those last.
	Recent func() map[string]bool
}

// New returns an empty queue.
func New() *Queue { return &Queue{index: -1, intn: rand.Intn} }

func (q *Queue) rnd(n int) int {
	if q.intn == nil {
		q.intn = rand.Intn
	}
	return q.intn(n)
}

// pushHistory records a visited index, keeping history bounded by maxHistory.
// -1 (no current track) is not a place Prev can return to and is skipped.
func (q *Queue) pushHistory(i int) {
	if i < 0 {
		return
	}
	q.history = append(q.history, i)
	if len(q.history) > maxHistory {
		// Drop the oldest entries into a fresh backing array so memory is bounded.
		q.history = append(q.history[:0:0], q.history[len(q.history)-maxHistory:]...)
	}
}

// shuffleOrder rebuilds order as a random permutation with `first` at position 0 (when
// in range, else fully random) and resets pos to 0.
func (q *Queue) shuffleOrder(first int) {
	n := len(q.tracks)
	q.order = make([]int, 0, n)
	pinned := first >= 0 && first < n
	if pinned {
		q.order = append(q.order, first)
	}
	for i := 0; i < n; i++ {
		if pinned && i == first {
			continue
		}
		q.order = append(q.order, i)
	}
	// Fisher–Yates over the tail, leaving a pinned first element in place.
	k := 0
	if pinned {
		k = 1
	}
	for i := len(q.order) - 1; i > k; i-- {
		j := k + q.rnd(i-k+1)
		q.order[i], q.order[j] = q.order[j], q.order[i]
	}
	q.spreadArtists(k)
	q.recentLast(k)
	q.pos = 0
}

// spreadWindow is how far ahead spreadArtists looks for a row by another artist.
const spreadWindow = 64

// spreadArtists swaps a row whose main artist is the one of the row before it with the next
// row, within spreadWindow, by another artist; with none ahead, with an earlier row where both
// fit. One artist then rarely plays twice in a row.
func (q *Queue) spreadArtists(from int) {
	for i := max(from, 1); i < len(q.order); i++ {
		prev := q.artistAt(i - 1)
		if prev == "" || q.artistAt(i) != prev {
			continue
		}
		swapped := false
		for j := i + 1; j < len(q.order) && j <= i+spreadWindow; j++ {
			if q.artistAt(j) != prev {
				q.order[i], q.order[j] = q.order[j], q.order[i]
				swapped = true
				break
			}
		}
		for j := max(from, 1); !swapped && j < i-1; j++ {
			if q.fits(j, q.artistAt(i)) && q.fits(i, q.artistAt(j)) {
				q.order[i], q.order[j] = q.order[j], q.order[i]
				swapped = true
			}
		}
	}
}

func (q *Queue) artistAt(pos int) string { return mainArtist(q.tracks[q.order[pos]]) }

// fits reports whether a row by artist placed at pos has other artists on both sides (the row
// now at pos aside).
func (q *Queue) fits(pos int, artist string) bool {
	return (pos == 0 || q.artistAt(pos-1) != artist) && (pos+1 >= len(q.order) || q.artistAt(pos+1) != artist)
}

func mainArtist(t deezer.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	if t.Artists[0].ID != "" {
		return t.Artists[0].ID
	}
	return t.Artists[0].Name
}

// recentLast moves the rows Recent reports as just played to the end of the cycle, in order.
func (q *Queue) recentLast(from int) {
	if q.Recent == nil {
		return
	}
	recent := q.Recent()
	if len(recent) == 0 {
		return
	}
	tail := q.order[from:]
	fresh := make([]int, 0, len(tail))
	var played []int
	for _, i := range tail {
		if recent[q.tracks[i].ID] {
			played = append(played, i)
		} else {
			fresh = append(fresh, i)
		}
	}
	copy(tail, append(fresh, played...))
}

// ensureOrder rebuilds the shuffle permutation if it has drifted out of sync
// with the track list (e.g. after InsertAfterCurrent with no current track).
func (q *Queue) ensureOrder() {
	if len(q.order) != len(q.tracks) {
		q.shuffleOrder(q.index)
	}
}

// syncPos repositions pos onto the current index within order after the cursor
// moved outside of Next (Prev history retrace, manual pick).
func (q *Queue) syncPos() {
	if !q.shuffle {
		return
	}
	for i, idx := range q.order {
		if idx == q.index {
			q.pos = i
			return
		}
	}
}

// Set replaces the queue contents with a copy of tracks and positions the
// cursor at start (clamped). History is cleared.
func (q *Queue) Set(tracks []deezer.Track, start int) {
	q.tracks = slices.Clone(tracks)
	q.version++
	q.history = nil
	q.order = nil
	q.ahead = 0
	if len(tracks) == 0 {
		q.index = -1
		return
	}
	if start < 0 {
		start = 0
	} else if start >= len(tracks) {
		start = len(tracks) - 1
	}
	q.index = start
	q.placing = true
	if q.shuffle {
		q.shuffleOrder(q.index)
	}
}

// Append adds tracks to the end without moving the cursor. Under shuffle the
// new tracks go to random positions after the current one, so the part of the
// cycle already played is not replayed.
func (q *Queue) Append(tracks ...deezer.Track) {
	if len(tracks) == 0 {
		return
	}
	n := len(q.tracks)
	q.tracks = append(q.tracks, tracks...)
	q.version++
	if q.shuffle && len(q.order) == n {
		lo := q.pos + 1
		if q.index < 0 {
			lo = 0
		}
		// The new rows in a random order, merged at random into the cycle after lo in one pass
		// (each slot takes a new row with the odds of the rows left): the same spread as
		// inserting each at a random place.
		add := make([]int, len(tracks))
		for i := range add {
			add[i] = n + i
		}
		for i := len(add) - 1; i > 0; i-- {
			j := q.rnd(i + 1)
			add[i], add[j] = add[j], add[i]
		}
		old := q.order[lo:]
		merged := make([]int, 0, len(q.order)+len(add))
		merged = append(merged, q.order[:lo]...)
		for len(old)+len(add) > 0 {
			if q.rnd(len(old)+len(add)) < len(add) {
				merged, add = append(merged, add[0]), add[1:]
			} else {
				merged, old = append(merged, old[0]), old[1:]
			}
		}
		q.order = merged
	}
}

// InsertAfterCurrent inserts tracks right after the current one (at the head when there
// is none) without moving the cursor and returns the position. Under shuffle they are
// placed right after the current position in the cycle too.
func (q *Queue) InsertAfterCurrent(tracks ...deezer.Track) int {
	if len(tracks) == 0 {
		return -1
	}
	at := q.insert(q.index+1, q.pos+1, tracks) // index == -1 (empty/no current) → insert at 0
	q.ahead += len(tracks)
	return at
}

// AddToQueue puts tracks after the current one and the rows placed there before them (Deezer's
// Add to queue), without moving the cursor, and returns the position; with no current row
// they go to the end. Under shuffle they take the same place in the cycle.
func (q *Queue) AddToQueue(tracks ...deezer.Track) int {
	if len(tracks) == 0 {
		return -1
	}
	if q.index < 0 {
		at := len(q.tracks)
		q.Append(tracks...)
		return at
	}
	ahead := min(q.ahead, len(q.tracks)-1-q.index)
	at := q.insert(q.index+1+ahead, q.pos+1+ahead, tracks)
	q.ahead = ahead + len(tracks)
	return at
}

// insert puts tracks at at in the list and, under shuffle, at opos in the cycle.
func (q *Queue) insert(at, opos int, tracks []deezer.Track) int {
	k := len(tracks)
	n := len(q.tracks)
	q.tracks = append(q.tracks, tracks...) // grow, then shift the tail right
	copy(q.tracks[at+k:], q.tracks[at:n])
	copy(q.tracks[at:at+k], tracks)
	q.version++
	// History entries at/after the insertion point name shifted tracks.
	for hi, h := range q.history {
		if h >= at {
			q.history[hi] = h + k
		}
	}
	if q.shuffle {
		if len(q.order) == n && q.index >= 0 {
			// Renumber the existing permutation, then splice the new indices in
			// right after the current position so they play next.
			for oi, idx := range q.order {
				if idx >= at {
					q.order[oi] = idx + k
				}
			}
			ins := make([]int, k)
			for i := range ins {
				ins[i] = at + i
			}
			opos = min(opos, len(q.order))
			q.order = append(q.order[:opos], append(ins, q.order[opos:]...)...)
		} else {
			q.order = nil // drifted; rebuilt lazily by ensureOrder
		}
	}
	return at
}

// Remove deletes the track at i and reports whether it did. The cursor follows its
// track; removing the current one keeps the cursor in place (clamped). History is
// remapped and the cycle loses the index.
func (q *Queue) Remove(i int) bool {
	if i < 0 || i >= len(q.tracks) {
		return false
	}
	if i >= q.index && i <= q.index+q.ahead && q.ahead > 0 {
		q.ahead-- // one of the placed rows, or the current one (the next of them takes its place)
	}
	q.tracks = append(q.tracks[:i], q.tracks[i+1:]...)
	q.version++
	hist := q.history[:0]
	for _, h := range q.history {
		if h == i {
			continue
		}
		if h > i {
			h--
		}
		hist = append(hist, h)
	}
	q.history = hist
	if len(q.tracks) == 0 {
		q.index = -1
		q.order = nil
		q.pos = 0
		return true
	}
	if q.index > i {
		q.index--
	} else if q.index >= len(q.tracks) {
		q.index = len(q.tracks) - 1
	}
	if q.shuffle {
		order := q.order[:0]
		for _, idx := range q.order {
			if idx == i {
				continue
			}
			if idx > i {
				idx--
			}
			order = append(order, idx)
		}
		q.order = order
		q.syncPos() // restore the order[pos] == index invariant
	}
	return true
}

// Truncate keeps the first n tracks and drops the rest in one step (Clear queue: what follows
// the playing track). History and the shuffle cycle lose the dropped rows; a cursor past the
// end comes back to the last track kept.
func (q *Queue) Truncate(n int) {
	n = max(n, 0)
	if n >= len(q.tracks) {
		return
	}
	clear(q.tracks[n:]) // the dropped tracks are not held by the array
	q.tracks = q.tracks[:n]
	q.version++
	q.ahead = max(0, min(q.ahead, n-1-q.index))
	hist := q.history[:0]
	for _, h := range q.history {
		if h < n {
			hist = append(hist, h)
		}
	}
	q.history = hist
	if n == 0 {
		q.index = -1
		q.order = nil
		q.pos = 0
		return
	}
	q.index = min(q.index, n-1)
	if q.shuffle {
		order := q.order[:0]
		for _, idx := range q.order {
			if idx < n {
				order = append(order, idx)
			}
		}
		q.order = order
		q.syncPos()
	}
}

// ClearUpcoming drops what plays after the current track in one step (Clear queue): the
// rows after it in list order, or under shuffle the rest of the shuffled cycle, whatever
// their place in the list. Without a current track the queue is emptied.
func (q *Queue) ClearUpcoming() {
	if q.index < 0 {
		q.Set(nil, -1)
		return
	}
	if !q.shuffle {
		q.Truncate(q.index + 1)
		return
	}
	q.ensureOrder()
	if q.pos+1 >= len(q.order) {
		return
	}
	drop := make([]bool, len(q.tracks))
	for _, i := range q.order[q.pos+1:] {
		drop[i] = true
	}
	newIdx := make([]int, len(q.tracks)) // old index -> new, -1 when dropped
	kept := q.tracks[:0]
	for i, t := range q.tracks {
		if drop[i] {
			newIdx[i] = -1
			continue
		}
		newIdx[i] = len(kept)
		kept = append(kept, t)
	}
	clear(q.tracks[len(kept):])
	q.tracks = kept
	q.version++
	q.ahead = 0
	hist := q.history[:0]
	for _, h := range q.history {
		if h < len(newIdx) && newIdx[h] >= 0 {
			hist = append(hist, newIdx[h])
		}
	}
	q.history = hist
	order := q.order[:0]
	for _, i := range q.order[:q.pos+1] {
		if newIdx[i] >= 0 {
			order = append(order, newIdx[i])
		}
	}
	q.order = order
	q.index = newIdx[q.index]
	q.syncPos()
}

// Move relocates the track at i to position j, reporting whether it did. The
// cursor, history and shuffle cycle all follow the tracks they referenced, so
// reordering never changes what's playing or what Prev retraces to.
func (q *Queue) Move(i, j int) bool {
	n := len(q.tracks)
	if i < 0 || i >= n || j < 0 || j >= n || i == j {
		return false
	}
	// Rotate the rows between the two by one.
	t := q.tracks[i]
	if i < j {
		copy(q.tracks[i:j], q.tracks[i+1:j+1])
	} else {
		copy(q.tracks[j+1:i+1], q.tracks[j:i])
	}
	q.tracks[j] = t
	q.version++
	q.ahead = 0
	// Remap an index through the remove-at-i + insert-at-j shuffle of positions.
	remap := func(x int) int {
		if x == i {
			return j
		}
		if x > i {
			x--
		}
		if x >= j {
			x++
		}
		return x
	}
	q.index = remap(q.index)
	for hi, h := range q.history {
		q.history[hi] = remap(h)
	}
	for oi, idx := range q.order {
		q.order[oi] = remap(idx) // order[pos]==index is preserved by the remap
	}
	return true
}

// Version returns the mutation counter for the track-list contents. See the
// field doc: bumped by Set/Append/Remove/Move/InsertAfterCurrent only.
func (q *Queue) Version() uint64 { return q.version }

// Tracks returns the underlying slice (read-only; do not mutate).
func (q *Queue) Tracks() []deezer.Track { return q.tracks }

// Len reports the number of queued tracks.
func (q *Queue) Len() int { return len(q.tracks) }

// Index returns the current cursor (−1 if empty).
func (q *Queue) Index() int { return q.index }

// Current returns the current track and whether one exists.
func (q *Queue) Current() (deezer.Track, bool) {
	if q.index < 0 || q.index >= len(q.tracks) {
		return deezer.Track{}, false
	}
	return q.tracks[q.index], true
}

// SetIndex moves the cursor (clamped) for a user pick, recording the previous position
// so Prev retraces. To align with a row already playing, use AlignIndex.
func (q *Queue) SetIndex(i int) {
	q.placing = false
	if i < 0 || i >= len(q.tracks) || i == q.index {
		return
	}
	if q.index >= 0 {
		q.pushHistory(q.index)
	}
	q.index = i
	q.ahead = 0
	q.syncPos()
}

// AlignIndex moves the cursor (clamped) without recording history, for a client that
// owns its queue: Set(tracks, 0) then AlignIndex(N). Real jumps use SetIndex.
func (q *Queue) AlignIndex(i int) {
	placing := q.placing
	q.placing = false
	if i < 0 || i >= len(q.tracks) || i == q.index {
		return
	}
	q.index = i
	q.ahead = 0
	if placing && q.shuffle {
		q.shuffleOrder(i) // the list's first row played: the whole cycle follows it
		return
	}
	q.syncPos()
}

// Mark is the cursor and history at one moment, for Restore.
type Mark struct {
	index, ahead int
	history      []int
}

// Mark records the cursor and history.
func (q *Queue) Mark() Mark { return Mark{q.index, q.ahead, slices.Clone(q.history)} }

// Restore puts the cursor and history back as m recorded them.
func (q *Queue) Restore(m Mark) {
	q.index, q.ahead, q.history = m.index, m.ahead, m.history
	q.syncPos()
}

// upNext is the row a step on plays: the cycle's next under shuffle, else the next in the list.
func (q *Queue) upNext() int {
	if q.shuffle && q.pos+1 < len(q.order) {
		return q.order[q.pos+1]
	}
	return q.index + 1
}

// stepped notes a cursor move from a position whose next row was want: playing on into the
// placed rows uses one up; any other move ends their run.
func (q *Queue) stepped(want int) {
	if q.index == want && q.ahead > 0 {
		q.ahead--
	} else {
		q.ahead = 0
	}
}

// Order is the shuffled play order (indexes into Tracks) from the current row on, nil while
// shuffle is off.
func (q *Queue) Order() []int {
	if !q.shuffle {
		return nil
	}
	q.ensureOrder()
	if q.pos >= len(q.order) {
		return nil
	}
	return slices.Clone(q.order[max(q.pos, 0):])
}

// Shuffle / Repeat accessors.
func (q *Queue) Shuffle() bool { return q.shuffle }
func (q *Queue) SetShuffle(on bool) {
	q.shuffle = on
	if on {
		q.shuffleOrder(q.index)
	} else {
		q.order = nil
	}
}
func (q *Queue) ToggleShuffle() bool { q.SetShuffle(!q.shuffle); return q.shuffle }
func (q *Queue) Repeat() Repeat      { return q.repeat }
func (q *Queue) SetRepeat(r Repeat)  { q.repeat = r }
func (q *Queue) CycleRepeat() Repeat { q.repeat = (q.repeat + 1) % 3; return q.repeat }

// Next advances the cursor by the shuffle and repeat rules and reports whether it
// moved to a playable track. RepeatOne advances normally here (see AdvanceAuto).
func (q *Queue) Next() bool {
	want := q.upNext()
	moved := q.next()
	if moved {
		q.stepped(want)
	}
	return moved
}

func (q *Queue) next() bool {
	q.placing = false
	if len(q.tracks) == 0 {
		return false
	}
	if q.shuffle && len(q.tracks) > 1 {
		q.ensureOrder()
		if q.index < 0 { // nothing current yet: the cycle starts at its head
			q.pos = 0
			q.index = q.order[0]
			return true
		}
		if q.pos+1 < len(q.order) {
			q.pushHistory(q.index)
			q.pos++
			q.index = q.order[q.pos]
			return true
		}
		// End of the shuffled cycle: stop under RepeatOff (matching linear
		// semantics), reshuffle and continue under RepeatAll.
		if q.repeat != RepeatAll {
			return false
		}
		q.pushHistory(q.index)
		q.reshuffleWrap()
		q.index = q.order[q.pos]
		return true
	}
	ni := q.index + 1
	if ni >= len(q.tracks) {
		if q.repeat != RepeatAll {
			return false
		}
		ni = 0
	}
	q.pushHistory(q.index)
	q.index = ni
	return true
}

// reshuffleWrap builds a fresh shuffled cycle for RepeatAll, avoiding an
// immediate repeat of the track that just finished.
func (q *Queue) reshuffleWrap() {
	prev := q.index
	q.shuffleOrder(-1)
	if len(q.order) > 1 && q.order[0] == prev {
		q.order[0], q.order[1] = q.order[1], q.order[0]
	}
}

// Prev steps back, retracing shuffle history when present.
func (q *Queue) Prev() bool {
	if len(q.tracks) == 0 {
		return false
	}
	q.ahead = 0
	if n := len(q.history); n > 0 {
		q.index = q.history[n-1]
		q.history = q.history[:n-1]
		q.syncPos()
		return true
	}
	if q.index > 0 {
		q.index--
		q.syncPos()
		return true
	}
	return false
}

// PeekNext returns the track Next would advance to without changing the queue, only
// in the deterministic cases (linear, RepeatAll wrap); ok is false under shuffle or
// RepeatOne. Callers use it to decide on a gapless preload.
func (q *Queue) PeekNext() (deezer.Track, bool) {
	if len(q.tracks) == 0 || q.shuffle || q.repeat == RepeatOne {
		return deezer.Track{}, false
	}
	ni := q.nextLinear()
	if ni < 0 {
		return deezer.Track{}, false
	}
	return q.tracks[ni], true
}

// nextLinear is the index after the cursor, or the first after the last under RepeatAll;
// -1 when there is none.
func (q *Queue) nextLinear() int {
	if q.index+1 < len(q.tracks) {
		return q.index + 1
	}
	if q.repeat == RepeatAll {
		return 0
	}
	return -1
}

// AdvanceLinear moves the cursor to the track PeekNext returned (linear +1 or a
// RepeatAll wrap), ignoring shuffle and RepeatOne, to follow a gapless swap. It reports
// whether it moved.
func (q *Queue) AdvanceLinear() bool {
	if len(q.tracks) == 0 {
		return false
	}
	ni := q.nextLinear()
	if ni < 0 {
		return false
	}
	q.pushHistory(q.index)
	want := q.index + 1
	q.index = ni
	q.syncPos()
	q.stepped(want)
	return true
}

// AdvanceAuto is called when a track ends naturally: RepeatOne replays the
// current track (reports true, cursor unchanged); otherwise it behaves like
// Next. Returns whether playback should continue.
func (q *Queue) AdvanceAuto() bool {
	if q.repeat == RepeatOne {
		_, ok := q.Current()
		return ok
	}
	return q.Next()
}
