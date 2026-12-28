package tui

import (
	"image"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLiveArtistPageRenders(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: skipping network test")
	}
	m := worstCaseModel(t, 150, 40)

	msg := openArtistCmd("UCRr1xG_2WIDs18a6cIiCxeA", m.artistSeq+1)()
	loaded, ok := msg.(ArtistLoadedMsg)
	if !ok {
		t.Fatalf("openArtistCmd returned %T, want ArtistLoadedMsg", msg)
	}
	if loaded.Error != nil {
		t.Fatalf("fetch: %v", loaded.Error)
	}
	m.artistSeq++
	nm, _ := m.handleArtistLoaded(loaded)
	m = nm.(Model)

	if m.openArtist == nil {
		t.Fatal("the artist page did not open")
	}
	t.Logf("%s — %d songs, %d releases", m.openArtist.Name, len(m.artistSongs), len(m.streamAlbums()))

	frame := m.View()
	if !strings.Contains(frame, m.openArtist.Name) {
		t.Error("the rendered frame does not name the artist")
	}
	if !strings.Contains(frame, "TOP SONGS") {
		t.Error("the panel title does not say what is listed")
	}
	if len(m.artistSongs) == 0 {
		t.Fatal("the artist page loaded no songs")
	}
	if want := onScreenPrefix(m.artistSongs[0].Title); !strings.Contains(frame, want) {
		t.Errorf("the first song %q is not on screen", m.artistSongs[0].Title)
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	m = nm.(Model)
	frame = m.View()
	if !strings.Contains(frame, "RELEASES") {
		t.Error("A did not switch the panel to releases")
	}
	albums := m.streamAlbums()
	if len(albums) == 0 {
		t.Fatal("the artist page loaded no releases")
	}
	if want := onScreenPrefix(albums[0].Title); !strings.Contains(frame, want) {
		t.Errorf("the first release %q is not on screen", albums[0].Title)
	}
	if !strings.Contains(frame, m.openArtist.Name) {
		t.Error("the releases view dropped the artist's name")
	}

	for _, mode := range []string{"songs", "releases"} {
		for i, line := range strings.Split(m.View(), "\n") {
			if len(line) > 0 && lineWidth(line) > 150 {
				t.Errorf("%s: line %d is %d cells wide", mode, i, lineWidth(line))
			}
		}
		nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
		m = nm.(Model)
	}
}

func lineWidth(s string) int { return lipgloss.Width(s) }

func onScreenPrefix(title string) string {
	const safe = 20
	r := []rune(title)
	if len(r) > safe {
		r = r[:safe]
	}
	return string(r)
}

func TestLiveArtistAlbumRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: skipping network test")
	}
	m := worstCaseModel(t, 150, 40)
	msg := openArtistCmd("UCRr1xG_2WIDs18a6cIiCxeA", m.artistSeq+1)()
	m.artistSeq++
	nm, _ := m.handleArtistLoaded(msg.(ArtistLoadedMsg))
	m = nm.(Model)

	songsBefore := len(m.artistSongs)
	releases := len(m.streamAlbums())
	name := m.openArtist.Name
	if songsBefore == 0 || releases == 0 {
		t.Fatalf("artist loaded with %d songs and %d releases", songsBefore, releases)
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	m = nm.(Model)
	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = nm.(Model)
	if cmd == nil {
		t.Fatal("enter on a release did not open it")
	}
	am, ok := cmd().(AlbumTracksMsg)
	if !ok {
		t.Fatalf("opening a release produced %T", cmd())
	}
	nm, _ = m.handleAlbumTracks(am)
	m = nm.(Model)
	if m.openAlbum == nil {
		t.Fatal("the release did not open")
	}
	if m.openArtist == nil {
		t.Fatal("opening a release lost the artist underneath it")
	}
	t.Logf("opened %q from %s", m.openAlbum.Title, name)

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(Model)
	if m.openAlbum != nil {
		t.Error("esc did not close the release")
	}
	if m.openArtist == nil {
		t.Fatal("esc left the artist page as well as the release")
	}
	if got := len(m.artistSongs); got != songsBefore {
		t.Errorf("the artist came back with %d songs, had %d", got, songsBefore)
	}
	if got := len(m.streamAlbums()); got != releases {
		t.Errorf("the artist came back with %d releases, had %d", got, releases)
	}
	if !strings.Contains(m.View(), name) {
		t.Error("the artist's name is not on screen after backing out")
	}
	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if got := nm.(Model); len(got.streamTracks()) != songsBefore {
		t.Errorf("A after the round trip listed %d songs, want %d", len(got.streamTracks()), songsBefore)
	}
}

func TestLiveArtistCoverIsItsOwn(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: skipping network test")
	}
	m := worstCaseModel(t, 150, 40)
	m.albumArtURL = "https://example/previous-album.jpg"
	m.albumArtImg = image.NewRGBA(image.Rect(0, 0, 544, 544))

	msg := openArtistCmd("UCRr1xG_2WIDs18a6cIiCxeA", m.artistSeq+1)()
	m.artistSeq++
	nm, cmd := m.handleArtistLoaded(msg.(ArtistLoadedMsg))
	m = nm.(Model)

	if m.albumArtImg != nil {
		t.Error("the previous album's cover is still on screen under the artist")
	}
	if m.artistArtURL == "" {
		t.Fatal("the artist page carried no photo")
	}
	if cmd == nil {
		t.Fatal("no fetch was started for the artist's photo")
	}
	art, ok := cmd().(AlbumArtLoadedMsg)
	if !ok {
		t.Fatalf("the art fetch produced %T", cmd())
	}
	if art.Err != nil {
		t.Fatalf("loading %s: %v", m.artistArtURL, art.Err)
	}
	if art.URL != m.artistArtURL {
		t.Errorf("loaded %q, want the artist's own %q", art.URL, m.artistArtURL)
	}
	if art.Seq != m.albumSeq {
		t.Errorf("art seq %d will be dropped by the handler, which wants %d", art.Seq, m.albumSeq)
	}
	b := art.Img.Bounds()
	t.Logf("artist photo %dx%d", b.Dx(), b.Dy())
}

func TestLiveAlbumFromArtistSong(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: skipping network test")
	}
	m := worstCaseModel(t, 150, 40)
	msg := openArtistCmd("UCRr1xG_2WIDs18a6cIiCxeA", m.artistSeq+1)()
	m.artistSeq++
	nm, _ := m.handleArtistLoaded(msg.(ArtistLoadedMsg))
	m = nm.(Model)
	if len(m.artistSongs) == 0 {
		t.Fatal("no songs on the artist page")
	}

	withAlbum := 0
	for _, s := range m.artistSongs {
		if s.AlbumBrowseID != "" {
			withAlbum++
		}
	}
	t.Logf("%d of %d songs link to their release", withAlbum, len(m.artistSongs))
	if withAlbum == 0 {
		t.Fatal("no song on the artist page links to its release")
	}

	m.activePanel = PanelSearch
	for i, s := range m.artistSongs {
		if s.AlbumBrowseID != "" {
			m.searchCursor = i
			break
		}
	}
	want := m.artistSongs[m.searchCursor]
	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = nm.(Model)
	if cmd == nil {
		t.Fatal("a on an artist's song opened nothing")
	}
	am, ok := cmd().(AlbumTracksMsg)
	if !ok {
		t.Fatalf("a produced %T", cmd())
	}
	nm, _ = m.handleAlbumTracks(am)
	m = nm.(Model)
	if m.openAlbum == nil {
		t.Fatal("the release did not open")
	}
	t.Logf("a on %q opened %q (%d tracks)", want.Title, m.openAlbum.Title, len(m.albumTracks))
	if m.openArtist == nil {
		t.Error("opening the release lost the artist underneath")
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(Model)
	if m.openAlbum != nil || m.openArtist == nil {
		t.Error("esc did not step back to the artist")
	}
	if len(m.artistSongs) == 0 {
		t.Error("the artist's songs did not survive the round trip")
	}
}
