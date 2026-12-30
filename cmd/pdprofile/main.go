//go:build pdprofile

// Command pdprofile measures the engine case by case: CPU ms,
// heap allocations per second, heap in use, private memory and goroutines over each case,
// with the engine on a real account and a real output device. It is built only with
// -tags pdprofile and ships nowhere. Plays are not reported (play reporting off); nothing in
// the library changes.
//
//	APPDATA=<throwaway> PD_ARL_FILE=<arl.txt> go run -tags pdprofile ./cmd/pdprofile -secs 60
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

type sample struct {
	cpu        time.Duration
	allocs     uint64
	heap       uint64
	private    uint64
	goroutines uint64
	at         time.Time
}

func read() sample {
	ms := []metrics.Sample{
		{Name: "/gc/heap/allocs:objects"},
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/sched/goroutines:goroutines"},
	}
	metrics.Read(ms)
	return sample{cpu: processCPU(), allocs: ms[0].Value.Uint64(), heap: ms[1].Value.Uint64(),
		private: privateBytes(), goroutines: ms[2].Value.Uint64(), at: time.Now()}
}

var secs = flag.Int("secs", 60, "seconds per case")

func measure(name string, setup func() string) {
	note := ""
	if setup != nil {
		note = setup()
	}
	time.Sleep(3 * time.Second) // past the start's loading
	runtime.GC()
	a := read()
	time.Sleep(time.Duration(*secs) * time.Second)
	b := read()
	d := b.at.Sub(a.at).Seconds()
	fmt.Printf("| %s | %d | %.0f | %.1f | %.1f → %.1f | %d | %s |\n", name,
		(b.cpu - a.cpu).Milliseconds(), float64(b.allocs-a.allocs)/d, float64(b.heap)/(1<<20),
		float64(a.private)/(1<<20), float64(b.private)/(1<<20), b.goroutines, note)
}

func main() {
	flag.Parse()
	only := map[string]bool{}
	for _, c := range flag.Args() {
		only[c] = true
	}
	want := func(c string) bool { return len(only) == 0 || only[c] }
	fmt.Printf("engine %s/%s, %d s per case\n\n", runtime.GOOS, runtime.GOARCH, *secs)
	fmt.Println("| case | CPU ms | allocs/s | heap MB | private MB | goroutines | stream |")
	fmt.Println("|---|---|---|---|---|---|---|")
	if want("idle-out") {
		measure("signed out, idle", nil)
	}
	arl, err := os.ReadFile(os.Getenv("PD_ARL_FILE"))
	if err != nil {
		fmt.Println("no ARL file")
		return
	}
	if !engine.Init(strings.TrimSpace(string(arl))) {
		fmt.Println("sign-in failed")
		return
	}
	c := engine.Client()
	c.SetAdsDisabled(true) // play reporting off: nothing is sent for these plays
	engine.SetVolume(0.02) // barely audible; the mix runs as at any volume above 0
	ch, err := c.Charts("0")
	if err != nil || len(ch.Tracks) < 3 {
		fmt.Println("charts:", err)
		return
	}
	tracks := ch.Tracks
	format := func() string { return engine.Format() }
	play := func(t deezer.Track) string {
		engine.Play(t.ID, t.DurationMS)
		waitPlaying()
		return format()
	}
	if want("idle-in") {
		measure("signed in, idle paused", func() string {
			play(tracks[0])
			engine.Pause()
			return "paused " + format()
		})
	}
	if want("mp3") {
		measure("MP3 320 track", func() string { engine.SetQuality(deezer.QualityHigh); return play(tracks[1]) })
	}
	if want("flac") {
		measure("FLAC track", func() string { engine.SetQuality(deezer.QualityLossless); return play(tracks[2]) })
	}
	if want("dsp") {
		measure("EQ, ReplayGain, speed 1.5", func() string {
			engine.SetEQJSON(`{"enabled":true,"preset":"rock"}`)
			engine.SetReplayGain(true)
			engine.SetPlaybackSpeed(1.5)
			return play(tracks[0])
		})
		engine.SetEQJSON(`{"enabled":false}`)
		engine.SetReplayGain(false)
		engine.SetPlaybackSpeed(1)
	}
	if want("crossfade") {
		measure("around a crossfade (8 s)", func() string {
			engine.SetQuality(deezer.QualityHigh)
			engine.SetCrossfadeMS(8000)
			js, _ := json.Marshal([]map[string]any{{"id": tracks[0].ID, "durationMs": tracks[0].DurationMS}, {"id": tracks[1].ID, "durationMs": tracks[1].DurationMS}})
			engine.QueueSet(string(js))
			engine.QueueSetIndex(0)
			play(tracks[0])
			engine.Seek(tracks[0].DurationMS - int64(*secs)*500) // the boundary in the middle of the window
			return "crossfade 8 s"
		})
		engine.SetCrossfadeMS(0)
	}
	for _, st := range []struct{ key, name, id string }{
		{"mp3-station", "MP3 station", os.Getenv("PD_MP3_STATION")},
		{"aac-station", "AAC station", os.Getenv("PD_AAC_STATION")},
	} {
		if want(st.key) && st.id != "" {
			measure(st.name, func() string {
				engine.SetQuality(deezer.QualityHigh)
				engine.PlayStation(st.id, nil)
				waitPlaying()
				return format() + " " + detail()
			})
		}
	}
	if want("hls-station") {
		if srv := hlsLoopback(); srv != nil {
			measure("HLS station (loopback, recorded HE-AAC as TS)", func() string {
				engine.Player().Play(&deezer.StreamPlan{CDNURL: srv.URL + "/live.m3u8", TrackID: "hls", Format: "HLS_64", Live: true, Codec: "hls", Quality: deezer.QualityHigh}, 0)
				waitPlaying()
				return detail()
			})
			srv.Close()
		}
	}
	engine.Stop()
}

func detail() string { d := engine.Details(); return d.Detail }

func waitPlaying() {
	deadline := time.Now().Add(20 * time.Second)
	for engine.State() != 2 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
}

// hlsLoopback serves a recorded ADTS stream (PD_HLS_ADTS) as a rolling HLS playlist of
// packed-audio segments of about 2 s on loopback.
func hlsLoopback() *httptest.Server {
	data, err := os.ReadFile(os.Getenv("PD_HLS_ADTS"))
	if err != nil {
		fmt.Println("no PD_HLS_ADTS file:", err)
		return nil
	}
	var segs [][]byte
	start := 0
	for i, n := 0, 0; i+7 < len(data); {
		if data[i] != 0xff || data[i+1]&0xf6 != 0xf0 {
			i++
			continue
		}
		l := int(data[i+3]&3)<<11 | int(data[i+4])<<3 | int(data[i+5]>>5)
		if l < 7 || i+l > len(data) {
			break
		}
		i += l
		if n++; n == 86 { // about 2 s of 1024-sample frames at a 44.1 kHz output
			segs = append(segs, data[start:i])
			start, n = i, 0
		}
	}
	if start < len(data) {
		segs = append(segs, data[start:])
	}
	if len(segs) == 0 {
		fmt.Println("PD_HLS_ADTS holds no ADTS frames")
		return nil
	}
	begin := time.Now()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := int(time.Since(begin) / (2 * time.Second))
		if strings.HasSuffix(r.URL.Path, ".m3u8") {
			var b bytes.Buffer
			fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXT-X-MEDIA-SEQUENCE:%d\n", now)
			for i := now; i < now+4; i++ {
				fmt.Fprintf(&b, "#EXTINF:2,\nseg/%d.aac\n", i)
			}
			w.Write(b.Bytes())
			return
		}
		var i int
		fmt.Sscanf(filepath.Base(r.URL.Path), "%d.aac", &i)
		w.Write(segs[i%len(segs)])
	}))
}
