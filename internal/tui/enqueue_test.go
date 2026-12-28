package tui

import (
	"testing"

	"ytmgo/internal/db"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"

	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

var albumForTest = ytmusic.Album{BrowseID: "MPREb_x", Title: "An Album"}

func enqueueModel(t *testing.T, n int) Model {
	t.Helper()
	isolateUserDirs(t)
	m := InitialModel()
	m.npOn = false
	m.playerState = player.StatePlaying
	m.activePage = PageStream
	m.activePanel = PanelSearch
	m.showingRecommendations = false
	for i := range n {
		m.results = append(m.results, search.Result{
			ID: "aaaaaaaaaa" + string(rune('a'+i)), Title: "Song", Uploader: "Artist", URL: "u",
		})
	}
	return m
}

func pressE(t *testing.T, m Model) Model {
	t.Helper()
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	return nm.(Model)
}

func pressUppercaseX(t *testing.T, m Model) Model {
	t.Helper()
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'X'}})
	out := nm.(Model)
	if d := out.downloader; d != nil {
		t.Cleanup(d.Close)
	}
	return out
}

func TestBulkDownloadDownloadsTheList(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := enqueueModel(t, 5)
	m = pressUppercaseX(t, m)
	if m.downloader == nil || len(m.downloader.Jobs()) != 5 {
		t.Fatalf("X queued %d download jobs, want all 5", len(m.downloader.Jobs()))
	}
	if m.activePage != PageDownloads {
		t.Errorf("X left the user on page %v, want the downloads page", m.activePage)
	}
}

func TestBulkDownloadIgnoredFromQueuePanel(t *testing.T) {
	m := enqueueModel(t, 5)
	m.activePanel = PanelQueue
	if got := pressUppercaseX(t, m); got.downloader != nil && len(got.downloader.Jobs()) != 0 {
		t.Fatalf("X queued download jobs with the focus in the queue, want none")
	}
}

func TestBulkDownloadSkipsAlbumGrid(t *testing.T) {
	m := enqueueModel(t, 5)
	m.albumMode = true
	if got := pressUppercaseX(t, m); got.downloader != nil && len(got.downloader.Jobs()) != 0 {
		t.Fatalf("X queued download jobs from the album grid, want none")
	}
}

func TestBulkDownloadSkipsQueuedTracks(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := enqueueModel(t, 5)
	m = pressUppercaseX(t, m)
	before := len(m.downloader.Jobs())
	m = pressUppercaseX(t, m)
	if got := len(m.downloader.Jobs()); got != before {
		t.Fatalf("X queued %d jobs on a second press, want it to stay at %d", got, before)
	}
}

func TestBulkDownloadSkipsDownloadedTracks(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := enqueueModel(t, 5)
	pl := db.Playlist{
		Name: "Mixed",
		Tracks: []queue.Track{
			{ID: "t1", Title: "Track 1", URL: "https://youtube.com/watch?v=1", Downloaded: false},
			{ID: "t2", Title: "Track 2", URL: "/local/path/song.mp3", Downloaded: true},
			{ID: "t3", Title: "Track 3", URL: "https://youtube.com/watch?v=3", Downloaded: false},
		},
	}
	m.activePage = PagePlaylists
	m.plOpen = &pl
	m.activePanel = PanelSearch

	m = pressUppercaseX(t, m)
	if m.downloader == nil || len(m.downloader.Jobs()) != 2 {
		t.Fatalf("X queued %d jobs, want 2 (skipping the downloaded one)", len(m.downloader.Jobs()))
	}
}

func TestEnqueueAllQueuesTheList(t *testing.T) {
	m := enqueueModel(t, 5)
	m = pressE(t, m)
	if got := m.queue.Len(); got != 5 {
		t.Fatalf("queue has %d tracks, want all 5", got)
	}
	for i, tr := range m.queue.Tracks() {
		if tr.ID != m.results[i].ID {
			t.Errorf("position %d: queued %q, want %q", i, tr.ID, m.results[i].ID)
		}
	}
}

func TestEnqueueAllIgnoredFromQueuePanel(t *testing.T) {
	m := enqueueModel(t, 5)
	m.activePanel = PanelQueue
	if got := pressE(t, m).queue.Len(); got != 0 {
		t.Fatalf("queued %d tracks with the focus in the queue, want none", got)
	}
}

func TestEnqueueAllSkipsAlbumGrid(t *testing.T) {
	m := enqueueModel(t, 5)
	m.albumMode = true
	if got := pressE(t, m).queue.Len(); got != 0 {
		t.Fatalf("queued %d tracks from the album grid, want none", got)
	}
}

func TestEnqueueAllPrefersTheOpenTracklist(t *testing.T) {
	m := enqueueModel(t, 5)
	m.openAlbum = &albumForTest
	m.albumTracks = []search.Result{{ID: "bbbbbbbbbbb", Title: "Album cut", URL: "u"}}
	m = pressE(t, m)
	if got := m.queue.Len(); got != 1 {
		t.Fatalf("queued %d tracks, want the 1 album track", got)
	}
	if id := m.queue.Tracks()[0].ID; id != "bbbbbbbbbbb" {
		t.Errorf("queued %q, want the album track", id)
	}
}

func TestAlbumKeyStillQueuesTheAlbum(t *testing.T) {
	m := enqueueModel(t, 0)
	m.openAlbum = &albumForTest
	m.albumTracks = []search.Result{
		{ID: "ccccccccccc", Title: "One", URL: "u"},
		{ID: "ddddddddddd", Title: "Two", URL: "u"},
	}
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = nm.(Model)
	if got := m.queue.Len(); got != 2 {
		t.Fatalf("queue has %d tracks, want the album's 2", got)
	}
	if id := m.queue.Tracks()[0].ID; id != "ccccccccccc" {
		t.Errorf("first queued %q, want album order", id)
	}
}
