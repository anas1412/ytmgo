package tui

import (
	"testing"

	"ytmgo/internal/search"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

func toModel(nm tea.Model) Model {
	if m, ok := nm.(Model); ok {
		return m
	}
	return *nm.(*Model)
}

func TestBrowseRestoreNested(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.activePage = PageStream
	m.activePanel = PanelSearch
	m.searchCursor = 6
	m.searchOffset = 0

	m.saveBrowseRestore()

	artist := ytmusic.ArtistPage{
		Name: "Test Artist",
		Albums: []ytmusic.Album{
			{Title: "Album 0", BrowseID: "alb0"},
			{Title: "Album 1", BrowseID: "alb1"},
			{Title: "Album 2", BrowseID: "alb2"},
		},
	}
	m.openArtist = &artist
	m.artistShowsAlbums = true
	m.albumMode = true
	m.searchCursor = 2

	m.saveBrowseRestore()

	if m.preBrowseCursor != 6 {
		t.Fatalf("saveBrowseRestore overwrote preBrowseCursor with %d, want 6", m.preBrowseCursor)
	}

	album := artist.Albums[2]
	m.openAlbum = &album
	m.albumTracks = []search.Result{
		{ID: "track1", Title: "Track 1"},
	}
	m.searchCursor = 0

	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = toModel(nm)

	if m.openAlbum != nil {
		t.Fatalf("first Esc should have closed the album")
	}
	if m.openArtist == nil {
		t.Fatalf("first Esc should keep the artist open")
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = toModel(nm)

	if m.openArtist != nil {
		t.Fatalf("second Esc should have closed the artist")
	}
	if m.searchCursor != 6 {
		t.Fatalf("searchCursor after nested browse esc-esc = %d, want 6", m.searchCursor)
	}
}

func TestBrowseRestoreClampsOffset(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.activePage = PageStream
	m.activePanel = PanelSearch
	m.searchCursor = 15
	m.searchOffset = 0
	m.saveBrowseRestore()

	artist := ytmusic.ArtistPage{Name: "Artist"}
	m.openArtist = &artist

	m.height = 15
	m.restoreBrowseRestore()

	if m.searchCursor != 15 {
		t.Fatalf("searchCursor = %d, want 15", m.searchCursor)
	}
	vis := m.visibleItems()
	if m.searchCursor < m.searchOffset || m.searchCursor >= m.searchOffset+vis {
		t.Errorf("searchCursor %d not within [offset=%d, offset+vis=%d)",
			m.searchCursor, m.searchOffset, m.searchOffset+vis)
	}
}

func TestCtrlCQuitsImmediately(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c should return tea.Quit cmd")
	}
	if !toModel(nm).quitting {
		t.Fatal("ctrl+c should set quitting = true")
	}
}

func TestCtrlCQuitsWhileConfirming(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = toModel(nm)
	if !m.isConfirming() {
		t.Fatal("q should enter confirmation mode")
	}

	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c while confirming should return tea.Quit cmd")
	}
	if !toModel(nm).quitting {
		t.Fatal("ctrl+c while confirming should set quitting = true")
	}
}

func TestQuitConfirmationWithQ(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = toModel(nm)
	if cmd != nil {
		t.Fatal("q should not quit immediately")
	}
	if !m.isConfirming() || m.confirmAction != confirmQuit {
		t.Fatal("q should prompt for quit confirmation")
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = toModel(nm)
	if m.isConfirming() {
		t.Fatal("esc should cancel confirmation")
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = toModel(nm)
	nm, cmd = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter should quit when confirming quit")
	}
	if !toModel(nm).quitting {
		t.Fatal("quitting should be true after Enter")
	}
}
