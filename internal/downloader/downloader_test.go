package downloader

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		`AC/DC - Back In Black`: `AC_DC - Back In Black`,
		`What? "Why" <A>|B:C*D`: `What_ _Why_ _A__B_C_D`,
		`ラブ・ストーリーは突然に`:          `ラブ・ストーリーは突然に`,
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Artist - Song sZxzPcT1Meg.m4a")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if got := findExisting(dir, "sZxzPcT1Meg"); got != path {
		t.Fatalf("findExisting = %q, want %q", got, path)
	}
	if got := findExisting(dir, "missing1234"); got != "" {
		t.Fatalf("findExisting for absent id = %q, want empty", got)
	}
	if got := findExisting(filepath.Join(dir, "nope"), "x"); got != "" {
		t.Fatalf("findExisting on missing dir = %q, want empty", got)
	}
}

func newIdle(t *testing.T, outDir, format string) *Downloader {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	d := New(outDir, format)
	t.Cleanup(d.Close)
	return d
}

func TestStemFor(t *testing.T) {
	cases := []struct{ uploader, title, stem, want string }{
		{"Mild High Club", "Homage", "", "Mild High Club - Homage"},
		{"Mild High Club", "Homage", "01 - Homage", "01 - Homage"},
		{"AC/DC", "Back In Black", "", "AC_DC - Back In Black"},
		{"Artist", "A/B", "03 - A/B", "03 - A_B"},
	}
	for _, c := range cases {
		if got := stemFor(c.uploader, c.title, c.stem); got != c.want {
			t.Errorf("stemFor(%q,%q,%q) = %q, want %q", c.uploader, c.title, c.stem, got, c.want)
		}
	}
}

func TestIsDownloadedFollowsTheFormat(t *testing.T) {
	dir := t.TempDir()
	d := newIdle(t, dir, "m4a")
	if err := os.WriteFile(filepath.Join(dir, "Artist - Song.m4a"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if !d.IsDownloaded("zzz", "Song", "Artist", dir) {
		t.Error("the m4a on disk was not found")
	}
	d.SetFormat("mp3")
	if d.IsDownloaded("zzz", "Song", "Artist", dir) {
		t.Error("after switching to mp3 the m4a still counts as downloaded")
	}
}

func TestIsDownloadedFindsRenamedFiles(t *testing.T) {
	dir := t.TempDir()
	d := newIdle(t, dir, "m4a")
	if err := os.WriteFile(filepath.Join(dir, "Whatever sZxzPcT1Meg.m4a"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if !d.IsDownloaded("sZxzPcT1Meg", "Different Title", "Different Artist", dir) {
		t.Error("the trackID fallback did not match")
	}
	if d.IsDownloaded("notthisone", "Different Title", "Different Artist", dir) {
		t.Error("an unrelated trackID matched")
	}
}

func TestEnqueueSkipsWhatIsAlreadyThere(t *testing.T) {
	dir := t.TempDir()
	d := newIdle(t, dir, "m4a")
	path := filepath.Join(dir, "Artist - Song.m4a")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}

	d.Enqueue("zzz", "Song", "Artist", "https://example/x", dir, "")
	select {
	case ev := <-d.Progress():
		if ev.Status != StatusSkipped {
			t.Errorf("status %v, want StatusSkipped", ev.Status)
		}
		if ev.FilePath != path {
			t.Errorf("file path %q, want %q", ev.FilePath, path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no progress event for an already-downloaded track")
	}
	if n := len(d.Jobs()); n != 0 {
		t.Errorf("an already-downloaded track created %d jobs, want 0", n)
	}
}

func TestHasPendingJob(t *testing.T) {
	dir := t.TempDir()
	d := newIdle(t, dir, "m4a")

	if d.HasPendingJob("abc") {
		t.Error("an empty downloader reports a pending job")
	}
	d.Enqueue("abc", "Song", "Artist", "https://example/x", dir, "")

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		jobs := d.Jobs()
		if len(jobs) == 1 && jobs[0].Status == StatusFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	jobs := d.Jobs()
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	if jobs[0].Status != StatusFailed {
		t.Fatalf("job status %v, want StatusFailed (no yt-dlp on PATH)", jobs[0].Status)
	}
	if d.HasPendingJob("abc") {
		t.Error("a failed job still blocks a retry")
	}
}

func TestJobsAreSnapshots(t *testing.T) {
	dir := t.TempDir()
	d := newIdle(t, dir, "m4a")
	d.Enqueue("abc", "Song", "Artist", "https://example/x", dir, "")

	first := d.Jobs()
	if len(first) != 1 {
		t.Fatalf("got %d jobs, want 1", len(first))
	}
	second := d.Jobs()
	if first[0] == second[0] {
		t.Error("two calls handed back the same pointer, so neither is a snapshot")
	}
}

func TestProgressPatternMatchesYtDlp(t *testing.T) {
	for _, c := range []struct {
		line string
		want string
	}{
		{"[download]   0.0% of 8.06MiB at 1.00MiB/s", "0.0"},
		{"[download]  45.3% of ~8.06MiB", "45.3"},
		{"[download] 100.0% of 8.06MiB in 00:03", "100.0"},
		{"[download] Destination: x.webm", ""},
		{"[ExtractAudio] Destination: x.m4a", ""},
	} {
		m := progressRe.FindStringSubmatch(c.line)
		got := ""
		if len(m) > 1 {
			got = m[1]
		}
		if got != c.want {
			t.Errorf("%q matched %q, want %q", c.line, got, c.want)
		}
	}
}
