package accountdata

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

func useDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	prev := baseFn
	baseFn = func() (string, error) { return d, nil }
	t.Cleanup(func() { baseFn = prev })
	return d
}

func queries(list []Query) string {
	var qs []string
	for _, e := range list {
		qs = append(qs, e.Q)
	}
	return strings.Join(qs, "|")
}

// Newest first, one entry per station, per account, without streams; the queries of the same
// account stay beside them in its one file.
func TestStationsAndQueriesShareTheAccountFile(t *testing.T) {
	d := useDir(t)
	a := deezer.Station{ID: "1", Name: "One", Streams: []deezer.StationStream{{Bitrate: 128, URL: "u"}}}
	b := deezer.Station{ID: "2", Name: "Two"}
	for _, st := range []deezer.Station{a, b, a} {
		if err := SetStation("u1", st, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := AddQuery("u1", "daft punk"); err != nil {
		t.Fatal(err)
	}
	got := Stations("u1")
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" || got[0].Streams != nil {
		t.Fatalf("stations %+v", got)
	}
	if !HasStation("u1", "2") || HasStation("u2", "2") || len(Stations("u2")) != 0 || len(Queries("u2", 0)) != 0 {
		t.Fatal("an account's data leaks to another")
	}
	if err := SetStation("u1", deezer.Station{ID: "1"}, false); err != nil || HasStation("u1", "1") {
		t.Fatalf("removed: %v, still there %v", err, HasStation("u1", "1"))
	}
	if queries(Queries("u1", 0)) != "daft punk" {
		t.Fatal("a station change lost the queries")
	}
	files, _ := filepath.Glob(filepath.Join(d, "accounts", "*"))
	if len(files) != 1 || filepath.Base(files[0]) != "u1.json" {
		t.Fatalf("files %v, want one account file and no temporary one", files)
	}
	if err := SetStation("", b, true); err != nil || len(Stations("")) != 0 {
		t.Fatal("no account keeps favorites")
	}
}

// The separate lists of before are read once and replaced by the account's file.
func TestOldFilesCarriedOver(t *testing.T) {
	d := useDir(t)
	for dir, body := range map[string]string{"stations": `[{"id":"7","name":"Seven"}]`, "search-queries": `[{"q":"old"}]`} {
		_ = os.MkdirAll(filepath.Join(d, dir), 0o700)
		if err := os.WriteFile(filepath.Join(d, dir, "u1.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !HasStation("u1", "7") || queries(Queries("u1", 0)) != "old" {
		t.Fatal("the old lists were not read")
	}
	if err := AddQuery("u1", "new"); err != nil {
		t.Fatal(err)
	}
	if queries(Queries("u1", 0)) != "new|old" || !HasStation("u1", "7") {
		t.Fatal("the old lists were lost in the move")
	}
	for _, dir := range []string{"stations", "search-queries"} {
		if _, err := os.Stat(filepath.Join(d, dir, "u1.json")); err == nil {
			t.Fatalf("%s/u1.json left behind", dir)
		}
	}
}

func TestAddQueryKeepsNewestFirstWithoutDuplicates(t *testing.T) {
	useDir(t)
	for _, q := range []string{"daft punk", "  Justice ", "DAFT   Punk", "", "   "} {
		if err := AddQuery("1", q); err != nil {
			t.Fatal(err)
		}
	}
	if got := queries(Queries("1", 0)); got != "DAFT Punk|Justice" {
		t.Fatalf("got %q", got)
	}
}

func TestAddQueryCapsAndSkipsLongQueries(t *testing.T) {
	useDir(t)
	for i := range MaxQueries + 5 {
		_ = AddQuery("1", fmt.Sprintf("q%d", i))
	}
	_ = AddQuery("1", strings.Repeat("x", MaxQueryLen+1))
	list := Queries("1", 0)
	if len(list) != MaxQueries || list[0].Q != fmt.Sprintf("q%d", MaxQueries+4) {
		t.Fatalf("got %d entries, first %q", len(list), list[0].Q)
	}
	if got := len(Queries("1", 3)); got != 3 {
		t.Fatalf("Queries(3) gave %d", got)
	}
}

func TestRemoveAndClearQueries(t *testing.T) {
	useDir(t)
	_ = AddQuery("1", "a")
	_ = AddQuery("1", "b")
	if err := RemoveQuery("1", " A "); err != nil {
		t.Fatal(err)
	}
	if got := queries(Queries("1", 0)); got != "b" {
		t.Fatalf("after Remove: %q", got)
	}
	if err := ClearQueries("1"); err != nil {
		t.Fatal(err)
	}
	if err := ClearQueries("1"); err != nil {
		t.Fatal("a second Clear failed:", err)
	}
	if got := Queries("1", 0); len(got) != 0 {
		t.Fatalf("after Clear: %v", got)
	}
}

func TestCorruptFileReadsEmpty(t *testing.T) {
	d := useDir(t)
	_ = os.MkdirAll(filepath.Join(d, "accounts"), 0o700)
	if err := os.WriteFile(filepath.Join(d, "accounts", "1.json"), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if len(Queries("1", 0)) != 0 || len(Stations("1")) != 0 {
		t.Fatal("a broken file read as data")
	}
	if err := AddQuery("1", "x"); err != nil || queries(Queries("1", 0)) != "x" {
		t.Fatalf("Add over a corrupt file: %v %q", err, queries(Queries("1", 0)))
	}
}

// A file that does not parse is set aside before anything is written over it: the stations
// and queries in it can still be recovered.
func TestCorruptFileKeptAside(t *testing.T) {
	d := useDir(t)
	dir := filepath.Join(d, "accounts")
	_ = os.MkdirAll(dir, 0o700)
	bad := []byte(`{"stations":[{"id":"7","name":"Seven"}],"queries":[{"q":"x"}]` + "\x00")
	if err := os.WriteFile(filepath.Join(dir, "1.json"), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AddQuery("1", "y"); err != nil {
		t.Fatal(err)
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "1.json.bad-*"))
	if len(kept) != 1 {
		t.Fatalf("the unreadable file was not kept aside: %v", kept)
	}
	if b, _ := os.ReadFile(kept[0]); string(b) != string(bad) {
		t.Fatal("the file kept aside is not the unreadable one")
	}
}

// A change another app wrote to the file shows here without a restart.
func TestOtherAppChangeSeen(t *testing.T) {
	d := useDir(t)
	if err := SetStation("1", deezer.Station{ID: "a"}, true); err != nil {
		t.Fatal(err)
	}
	if HasStation("1", "b") {
		t.Fatal("b before anyone added it")
	}
	time.Sleep(20 * time.Millisecond) // a file time of its own
	other := `{"stations":[{"id":"b"},{"id":"a"}],"queries":null}`
	if err := os.WriteFile(filepath.Join(d, "accounts", "1.json"), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	if !HasStation("1", "b") {
		t.Fatal("another app's favorite station is not seen")
	}
}

// Two apps adding stations at once keep each other's: each change is made on the file as it
// stands under the lock.
func TestTwoProcesses(t *testing.T) {
	if dir := os.Getenv("ACCOUNTDATA_HELPER_DIR"); dir != "" {
		return // the helper's own run, below
	}
	d := useDir(t)
	const each = 25
	var cmds []*exec.Cmd
	for _, who := range []string{"p", "q"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAddStations$")
		cmd.Env = append(os.Environ(), "ACCOUNTDATA_HELPER_DIR="+d, "ACCOUNTDATA_HELPER_WHO="+who)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(Stations("1")); n != 2*each {
		t.Fatalf("%d stations after two apps added %d each", n, each)
	}
}

// TestHelperAddStations is the other app of TestTwoProcesses.
func TestHelperAddStations(t *testing.T) {
	dir, who := os.Getenv("ACCOUNTDATA_HELPER_DIR"), os.Getenv("ACCOUNTDATA_HELPER_WHO")
	if dir == "" {
		t.Skip("run by TestTwoProcesses")
	}
	baseFn = func() (string, error) { return dir, nil }
	for i := range 25 {
		if err := SetStation("1", deezer.Station{ID: fmt.Sprintf("%s%d", who, i)}, true); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUserIDStaysInFolder(t *testing.T) {
	d := useDir(t)
	_ = AddQuery(`..\..\evil`, "x")
	_ = SetStation("../../evil", deezer.Station{ID: "1"}, true)
	if _, err := os.Stat(filepath.Join(d, "accounts", "evil.json")); err != nil {
		t.Fatalf("the path id left the folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(d), "evil.json")); err == nil {
		t.Fatal("wrote outside the folder")
	}
}

func TestConcurrentChanges(t *testing.T) {
	useDir(t)
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = AddQuery("1", fmt.Sprintf("q%d", i%10))
			_ = SetStation("1", deezer.Station{ID: fmt.Sprint(i % 5)}, true)
		}()
	}
	wg.Wait()
	if q, s := len(Queries("1", 0)), len(Stations("1")); q != 10 || s != 5 {
		t.Fatalf("%d queries and %d stations, want 10 and 5", q, s)
	}
}

// A file that cannot be read (locked, a drive gone) is not "no file": a change fails instead
// of writing its edit of nothing over it.
func TestUnreadableFileIsNotOverwritten(t *testing.T) {
	useDir(t)
	p, err := path("7")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p, 0o700); err != nil { // reading a folder fails, as a locked file does
		t.Fatal(err)
	}
	if err := SetScrobbles("7", nil); err == nil {
		t.Fatal("a change went through over a file that could not be read")
	}
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		t.Fatal("the unreadable file was replaced")
	}
}
