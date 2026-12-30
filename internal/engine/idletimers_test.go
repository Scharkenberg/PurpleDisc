package engine

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"runtime/trace"
	"sort"
	"strings"
	"testing"
	"time"

	xtrace "golang.org/x/exp/trace"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// idleWindow is how long the idle engine is traced; idleWakesMax how often one goroutine may
// wake in it. A periodic timer of a second or faster wakes its goroutine idleWindow/period
// times; a goroutine woken once (a timeout armed before, the test's own sleep) passes.
const (
	idleWindow   = 3 * time.Second
	idleWakesMax = 2
)

// TestStoppedEngineKeepsNoTimer starts the player, the episode loop, the service loop, the
// control server with an event-stream subscriber and a host waiting for a change, as a
// signed-in desktop has them, with nothing playing; then traces the runtime and fails for any
// goroutine that wakes periodically (a ticker or a sleep loop).
func TestStoppedEngineKeepsNoTimer(t *testing.T) {
	if testing.Short() {
		t.Skip("traces the runtime for a few seconds")
	}
	p, err := audio.NewPlayer()
	if err != nil {
		t.Skipf("no audio output here: %v", err)
	}
	mu.Lock()
	prev := player
	player = p
	p.OnStateChange(signalChange)
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		player = prev
		mu.Unlock()
		p.Close()
	})

	ensureEpisodeLoop()
	tickerOnce.Do(func() { go serviceTicker() })
	ctrlMu.Lock()
	srv := rebuildControlServer(control.Config{Addr: "127.0.0.1:0"}, deezer.New("idle-test"), "127.0.0.1:0")
	ctrlMu.Unlock()
	if srv == nil {
		t.Fatal("control server did not start")
	}
	t.Cleanup(func() {
		ctrlMu.Lock()
		rebuildControlServer(control.Config{}, nil)
		ctrlMu.Unlock()
	})

	// A remote following the event stream (the web remote, a Connect controller).
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+srv.Addr()+"/events", nil)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
		go func() {
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
			}
		}()
	}
	// A host in the background, waiting for the engine's change.
	go func() {
		var gen int64
		for ctx.Err() == nil {
			gen = WaitChange(gen, time.Minute)
		}
	}()
	time.Sleep(500 * time.Millisecond) // everything started settles

	var buf bytes.Buffer
	if err := trace.Start(&buf); err != nil {
		t.Skipf("trace: %v", err)
	}
	time.Sleep(idleWindow)
	trace.Stop()

	wakes, where, err := goroutineWakes(&buf)
	if err != nil {
		t.Fatalf("read trace: %v", err)
	}
	var bad []string
	for g, n := range wakes {
		// The tracer's own goroutines (its CPU sample reader and its generation advancer) and the
		// runtime's memory work, which runs after the package's other tests left garbage.
		if runtimeOwn(where[g]) {
			continue
		}
		if n > idleWakesMax {
			bad = append(bad, fmt.Sprintf("goroutine %d woke %d times in %v, at:\n%s", g, n, idleWindow, where[g]))
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("a stopped engine keeps periodic wakes:\n%s", strings.Join(bad, "\n"))
	}
}

// runtimeOwn reports whether a goroutine that last slept at stack w is the runtime's own.
func runtimeOwn(w string) bool {
	for _, s := range []string{
		"runtime/trace.", "runtime.traceStartReadCPU", "runtime.(*traceAdvancerState)",
		"runtime.bgscavenge", "runtime.bgsweep", "runtime.gcBgMarkWorker", "runtime.forcegchelper",
		"runtime.runFinalizers", "runtime.runfinq", "runtime.runCleanups", "runtime.unique_runtime_registerUniqueMapCleanup",
	} {
		if strings.Contains(w, s) {
			return true
		}
	}
	return false
}

// The check sees what it is for: a 250 ms ticker wakes its goroutine about 12 times in the window.
func TestIdleTraceSeesATicker(t *testing.T) {
	if testing.Short() {
		t.Skip("traces the runtime for a few seconds")
	}
	done := make(chan struct{})
	go func() {
		tk := time.NewTicker(250 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
			case <-done:
				return
			}
		}
	}()
	defer close(done)
	var buf bytes.Buffer
	if err := trace.Start(&buf); err != nil {
		t.Skipf("trace: %v", err)
	}
	time.Sleep(idleWindow)
	trace.Stop()
	wakes, where, err := goroutineWakes(&buf)
	if err != nil {
		t.Fatalf("read trace: %v", err)
	}
	for g, n := range wakes {
		if strings.Contains(where[g], "TestIdleTraceSeesATicker") && n > idleWakesMax {
			return
		}
	}
	t.Fatal("the ticker's wakes were not seen")
}

// goroutineWakes counts, per goroutine, its moves from waiting to runnable in a trace, and
// where it last went to sleep (the stack of its last block).
func goroutineWakes(buf *bytes.Buffer) (map[xtrace.GoID]int, map[xtrace.GoID]string, error) {
	r, err := xtrace.NewReader(buf)
	if err != nil {
		return nil, nil, err
	}
	wakes := map[xtrace.GoID]int{}
	where := map[xtrace.GoID]string{}
	for {
		ev, err := r.ReadEvent()
		if err != nil {
			break // io.EOF at the end
		}
		if ev.Kind() != xtrace.EventStateTransition {
			continue
		}
		st := ev.StateTransition()
		if st.Resource.Kind != xtrace.ResourceGoroutine {
			continue
		}
		g := st.Resource.Goroutine()
		from, to := st.Goroutine()
		switch {
		case from == xtrace.GoWaiting && to == xtrace.GoRunnable:
			wakes[g]++
		case to == xtrace.GoWaiting:
			var sb strings.Builder
			for f := range st.Stack.Frames() {
				fmt.Fprintf(&sb, "  %s %s:%d\n", f.Func, f.File, f.Line)
			}
			where[g] = sb.String()
		}
	}
	return wakes, where, nil
}
