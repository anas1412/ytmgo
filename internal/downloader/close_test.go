package downloader

import (
	"runtime"
	"strings"
	"testing"
)

func liveWorkers() int {
	buf := make([]byte, 1<<20)
	var n int
	for {
		n = runtime.Stack(buf, true)
		if n < len(buf) {
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	live := 0
	for g := range strings.SplitSeq(string(buf[:n]), "\n\n") {
		if !strings.Contains(g, "(*Downloader).worker") {
			continue
		}
		live++
	}
	return live
}

func TestCloseWaitsForTheWorker(t *testing.T) {
	before := runtime.NumGoroutine()

	const n = 20
	ds := make([]*Downloader, 0, n)
	for range n {
		ds = append(ds, New(t.TempDir(), "m4a"))
	}
	if got := runtime.NumGoroutine(); got < before+n {
		t.Fatalf("%d goroutines after starting %d downloaders, want at least %d",
			got, n, before+n)
	}
	for _, d := range ds {
		d.Close()
	}

	if got := liveWorkers(); got > 1 {
		t.Errorf("%d download workers still running after Close — "+
			"Close returned before its worker stopped", got)
	}
}

func TestSendDoesNotBlockAfterClose(t *testing.T) {
	d := New(t.TempDir(), "m4a")
	for i := 0; i < cap(d.progress); i++ {
		d.send(ProgressEvent{TrackID: "x"})
	}
	d.Close()
	for range 100 {
		d.send(ProgressEvent{TrackID: "y"})
	}
}
