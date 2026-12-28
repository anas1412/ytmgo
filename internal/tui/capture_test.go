package tui

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"

	"ytmgo/internal/player"
	"ytmgo/internal/version"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestCaptureFrame(t *testing.T) {
	out := os.Getenv("YTMGO_CAPTURE")
	if out == "" {
		t.Skip("set YTMGO_CAPTURE=<path> to write a frame")
	}
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	ApplyTheme("tokyo-night")

	m := worstCaseModel(t, 150, 42)
	m.queue.Clear()
	m.activePage = PageStream
	m.activePanel = PanelSearch
	m.searchFocused = false
	m.settings.ShowHints = false
	version.Version = "v1.1.1"

	msg := openArtistCmd("UCRr1xG_2WIDs18a6cIiCxeA", m.artistSeq+1)()
	m.artistSeq++
	nm, _ := m.handleArtistLoaded(msg.(ArtistLoadedMsg))
	m = nm.(Model)
	m.searchCursor = 0

	for i, r := range m.artistSongs {
		if i >= 8 {
			break
		}
		m.queue.Add(m.resolveTrack(r))
	}
	m.queue.SetCurrentIndex(1)
	m.playerState = player.StatePlaying
	m.position = 112
	m.duration = 337
	m.volume = 80

	if cmd := loadAlbumArtCmd(m.artistArtURL, m.albumSeq); cmd != nil {
		if art, ok := cmd().(AlbumArtLoadedMsg); ok && art.Err == nil {
			m.albumArtImg = art.Img
			m.albumArtURL = art.URL
		}
	}
	if cmd := m.refreshCoverCmd(); cmd != nil {
		if cv, ok := cmd().(CoverLoadedMsg); ok && cv.Err == nil {
			m.coverImg = cv.Img
			m.coverURL = cv.URL
		}
	}
	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = nm.(Model)

	if cur, ok := m.queue.Current(); ok {
		m.lyricsSeq++
		if msg := fetchLyricsCmd(cur, m.lyricsSeq, nil)(); msg != nil {
			nm, _ = m.Update(msg)
			m = nm.(Model)
		}
	}

	if os.Getenv("YTMGO_CAPTURE_NOART") != "" {
		fill := func(src image.Image) image.Image {
			if src == nil {
				return nil
			}
			b := src.Bounds()
			out := image.NewRGBA(b)
			draw.Draw(out, b, &image.Uniform{color.RGBA{255, 0, 255, 255}}, image.Point{}, draw.Src)
			return out
		}
		m.albumArtImg = fill(m.albumArtImg)
		m.coverImg = fill(m.coverImg)
	}

	lipgloss.SetColorProfile(termenv.TrueColor)
	termenv.SetDefaultOutput(termenv.NewOutput(os.Stdout, termenv.WithProfile(termenv.TrueColor)))
	ApplyTheme("tokyo-night")

	if u := os.Getenv("YTMGO_CAPTURE_URLS"); u != "" {
		_ = os.WriteFile(u, []byte(m.albumArtURL+"\n"+m.coverURL+"\n"), 0o644)
	}

	if err := os.WriteFile(out, []byte(m.View()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", out)
}
