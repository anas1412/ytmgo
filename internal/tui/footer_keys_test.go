package tui

import (
	"strings"
	"testing"

	"ytmgo/internal/search"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFooterShowsAlbumAndArtist(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	bar := m.renderHelpBar()
	for _, want := range []string{"album", "artist", "copy link", "quit"} {
		if !strings.Contains(bar, want) {
			t.Errorf("the footer does not offer %q:\n%s", want, bar)
		}
	}
	for _, b := range Keys.ShortHelp() {
		if len(b.Keys()) == 0 || b.Help().Key == "" {
			t.Errorf("footer entry %q has no key behind it", b.Help().Desc)
		}
	}
	if got := Keys.ShortHelp()[0].Keys()[0]; got != Keys.Album.Keys()[0] {
		t.Errorf("the footer's album entry is bound to %q, not %q", got, Keys.Album.Keys()[0])
	}
	t.Logf("footer: %s", strings.TrimSpace(bar))
}

func TestAlbumKeyOpensOutsideAndQueuesInside(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.activePage = PageStream
	m.activePanel = PanelSearch
	m.results = []search.Result{{
		Title: "CHE.R.RY", Uploader: "YUI", AlbumBrowseID: "MPREb_GPU0kIvZxOF",
	}}

	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd == nil {
		t.Fatalf("a on a search result did nothing (status: %q)", nm.(Model).statusMessage)
	}

	m.openAlbum = &ytmusic.Album{BrowseID: "MPREb_GPU0kIvZxOF", Title: "CAN'T BUY MY LOVE"}
	m.albumTracks = []search.Result{
		{ID: "a1", Title: "One"}, {ID: "a2", Title: "Two"}, {ID: "a3", Title: "Three"},
	}
	before := m.queue.Len()
	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	got := nm.(Model)
	if added := got.queue.Len() - before; added != 3 {
		t.Errorf("a inside an album queued %d tracks, want 3", added)
	}

	rows := strings.Split(got.renderPanels(), "\n")
	if !strings.Contains(rows[0], "queue all songs") {
		t.Errorf("the ALBUM panel title does not say a queues all the songs:\n%s", rows[0])
	}
	strip := strings.Join(got.browseStrip(120, got.albumTracks), "\n")
	if !strings.Contains(strip, "queue all songs") {
		t.Errorf("the album strip does not say a queues all the songs:\n%s", strip)
	}
}
