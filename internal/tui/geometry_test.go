package tui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"ytmgo/internal/coverart"
	"ytmgo/internal/lyrics"
	"ytmgo/internal/mpris"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	"ytmgo/internal/visualizer"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func worstCaseModel(t *testing.T, w, h int) Model {
	t.Helper()
	isolateUserDirs(t)
	m := InitialModel()
	m.npOn = false
	m.lyricsOn = false

	nm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = nm.(Model)

	long := "ラブ・ストーリーは突然に - Love Story Wa Totsuzenni (Extended Album Version)"
	for range 30 {
		m.queue.Add(queue.Track{
			ID:          "sZxzPcT1Meg",
			Title:       long,
			Artist:      "小田和正 Kazumasa Oda and Friends Orchestra",
			Duration:    "4:48",
			DurationSec: 288,
		})
	}
	for range 20 {
		m.results = append(m.results, search.Result{
			ID: "m9SMT5ipbxk", Title: long, Uploader: "YOASOBI feat. somebody with a long name", Duration: 213,
		})
	}
	m.setStatus("Now playing: " + long + " — " + long)
	return m
}

func TestLayoutGeometry(t *testing.T) {
	sizes := [][2]int{{200, 50}, {150, 40}, {120, 35}, {110, 30}, {100, 28}, {90, 26}, {80, 24}}
	for _, size := range sizes {
		w, h := size[0], size[1]
		m := worstCaseModel(t, w, h)

		lines := strings.Split(m.View(), "\n")

		if len(lines) != h {
			t.Errorf("%dx%d: rendered %d lines, want exactly %d", w, h, len(lines), h)
		}
		for i, line := range lines {
			if lw := lipgloss.Width(line); lw > w {
				t.Errorf("%dx%d: line %d is %d cells wide (max %d): %.60q", w, h, i, lw, w, line)
			}
		}

		controlsRow := -1
		for i, line := range lines {
			if strings.Contains(line, "[space]") {
				controlsRow = i
				break
			}
		}
		panelsEnd := clickPanelStartY + m.panelHeight()
		if want := panelsEnd + 4; controlsRow != want {
			t.Errorf("%dx%d: controls rendered on row %d, mouse handler expects %d", w, h, controlsRow, want)
		}
	}
}

func TestLayoutGeometryAlbums(t *testing.T) {
	long := "Take Care (Deluxe Edition, Remastered, Anniversary Reissue)"
	for _, size := range [][2]int{{200, 50}, {120, 35}, {90, 26}, {80, 24}} {
		w, h := size[0], size[1]

		m := worstCaseModel(t, w, h)
		m.albumMode = true
		for range 25 {
			m.albums = append(m.albums, ytmusic.Album{
				BrowseID: "MPREb_x", Title: long,
				Artist: "小田和正 Kazumasa Oda and Friends", Year: "2015",
			})
		}
		checkPanelGeometry(t, m, w, h, "album list")

		alb := ytmusic.Album{Title: long, Artist: "Mild High Club"}
		m.openAlbum = &alb
		m.albumArtImg = image.NewRGBA(image.Rect(0, 0, 544, 544))
		m.albumArtURL = "https://example/album.jpg"
		for range 25 {
			m.albumTracks = append(m.albumTracks, search.Result{
				ID: "sZxzPcT1Meg", Title: "ラブ・ストーリーは突然に - " + long,
				Uploader: "Mild High Club", Duration: 214,
			})
		}
		checkPanelGeometry(t, m, w, h, "album tracks")
	}
}

func checkPanelGeometry(t *testing.T, m Model, w, h int, what string) {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) != h {
		t.Errorf("%s %dx%d: %d lines, want %d", what, w, h, len(lines), h)
	}
	for i, line := range lines {
		if lw := lipgloss.Width(line); lw > w {
			t.Errorf("%s %dx%d: line %d is %d cells (max %d)", what, w, h, i, lw, w)
		}
	}
	controls := -1
	for i, line := range lines {
		if strings.Contains(line, "⏮") {
			controls = i
			break
		}
	}
	if want := clickPanelStartY + m.panelHeight() + 4; controls != want {
		t.Errorf("%s %dx%d: controls on row %d, mouse expects %d", what, w, h, controls, want)
	}
}

func TestLayoutGeometrySettingsPage(t *testing.T) {
	m := worstCaseModel(t, 120, 35)
	m.switchPage(PageSettings)

	lines := strings.Split(m.View(), "\n")
	if len(lines) != 35 {
		t.Fatalf("settings page rendered %d lines, want 35", len(lines))
	}
	for i, line := range lines {
		if lw := lipgloss.Width(line); lw > 120 {
			t.Fatalf("settings page line %d is %d cells wide (max 120)", i, lw)
		}
	}
	controlsRow := -1
	for i, line := range lines {
		if strings.Contains(line, "[space]") {
			controlsRow = i
			break
		}
	}
	if want := clickPanelStartY + m.panelHeight() + 4; controlsRow != want {
		t.Fatalf("settings page controls on row %d, mouse handler expects %d", controlsRow, want)
	}
}

func TestLayoutGeometryNowPlaying(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 544, 544))
	for y := range 544 {
		for x := range 544 {
			img.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 90, 255})
		}
	}
	frame := make(visualizer.Frame, 64)
	for i := range frame {
		frame[i] = 100
	}

	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {100, 30}, {90, 26}, {80, 24}} {
		w, h := size[0], size[1]
		for _, kitty := range []bool{false, true} {
			if kitty {
				t.Setenv("TMUX", "")
				t.Setenv("KITTY_WINDOW_ID", "1")
			} else {
				t.Setenv("KITTY_WINDOW_ID", "")
				t.Setenv("TERM", "xterm-256color")
			}
			label := "now-playing"
			if kitty {
				label += " (kitty)"
			}

			m := worstCaseModel(t, w, h)
			m.npOn = true
			m.coverImg = img
			m.coverURL = "https://example/cover.jpg"
			m.vizFrame = frame
			checkPanelGeometry(t, m, w, h, label)

			m.coverImg = nil
			m.vizFrame = nil
			m.coverLoading = true
			checkPanelGeometry(t, m, w, h, label+" loading")
		}
	}
}

func TestNowPlayingRefusesShortTerminals(t *testing.T) {
	for _, size := range [][2]int{{150, 40}, {120, 35}, {100, 30}, {90, 24}, {80, 20}} {
		w, h := size[0], size[1]
		m := worstCaseModel(t, w, h)
		m.npOn = true
		resultsH, npH := m.leftPanelSplit()
		if npH == 0 {
			if !m.npFits() {
				continue
			}
			t.Errorf("%dx%d: panel collapsed although npFits() says it fits", w, h)
			continue
		}
		if resultsH < resultsMinRows {
			t.Errorf("%dx%d: results left with %d rows, below the %d minimum", w, h, resultsH, resultsMinRows)
		}
		if npH < npMinRows {
			t.Errorf("%dx%d: sub-panel got %d rows, below the %d minimum", w, h, npH, npMinRows)
		}
		if got := resultsH + npH; got != m.panelHeight()-4 {
			t.Errorf("%dx%d: split sums to %d, want %d", w, h, got, m.panelHeight()-4)
		}
	}
}

func TestCoverEscapesSurviveDiscardedFrames(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")

	img := image.NewRGBA(image.Rect(0, 0, 544, 544))
	for y := range 544 {
		for x := range 544 {
			img.Set(x, y, color.RGBA{uint8(x % 256), 40, 90, 255})
		}
	}

	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.playerState = player.StatePlaying
	m.coverImg = img
	m.coverURL = "https://example/a.jpg"
	m.coverSendN = coverSendFrames

	for i := range 3 {
		if !strings.Contains(m.View(), "\x1b_Ga=t") {
			t.Fatalf("render %d dropped the transmit even though Update still owes it", i)
		}
	}

	for range coverSendFrames {
		nm, _ := m.Update(tickMsg{})
		m = nm.(Model)
	}
	frame := m.View()
	if strings.Contains(frame, "\x1b_Ga=t") {
		t.Error("still re-transmitting the image after the countdown")
	}
	if !strings.Contains(frame, "\x1b_Ga=p") {
		t.Error("resident image is no longer being placed")
	}

	m.playerState = player.StateStopped
	m.coverClearN = coverSendFrames
	for i := range 3 {
		if !strings.Contains(m.View(), "\x1b_Ga=d") {
			t.Fatalf("render %d after closing dropped the delete", i)
		}
	}
	for range coverSendFrames {
		nm, _ := m.Update(tickMsg{})
		m = nm.(Model)
	}
	if strings.Contains(m.View(), "\x1b_Ga=d") {
		t.Error("still emitting the delete long after closing")
	}
}

func TestNewArtworkReplacesOld(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")

	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.playerState = player.StatePlaying
	m.queue.UpdateTrack("sZxzPcT1Meg", func(tr *queue.Track) {
		tr.CoverURL = "https://example/second.jpg"
	})

	nm, _ := m.Update(CoverLoadedMsg{URL: "https://example/second.jpg", Img: img})
	m = nm.(Model)
	if m.coverSendN <= 0 {
		t.Fatal("new artwork did not schedule a transmit")
	}
	if m.coverClearN <= 0 {
		t.Fatal("new artwork did not schedule a delete of the old image")
	}
	frame := m.View()
	if !strings.Contains(frame, "\x1b_Ga=d") || !strings.Contains(frame, "\x1b_Ga=t") {
		t.Error("frame should both drop the old image and send the new one")
	}
}

func TestCoverFollowsTrackWithAlbumOpen(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.queue.UpdateTrack("sZxzPcT1Meg", func(tr *queue.Track) {
		tr.CoverURL = "https://example/track.jpg"
	})
	m.albumCoverURL = "https://example/album.jpg"
	if got := m.desiredCoverURL(); got != "https://example/track.jpg" {
		t.Fatalf("desiredCoverURL = %q, want the playing track's art", got)
	}
}

func TestTransmitSurvivesMessageStorm(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")
	kittyResident = map[int]string{}

	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.queue.UpdateTrack("sZxzPcT1Meg", func(tr *queue.Track) {
		tr.CoverURL = "https://example/cover.jpg"
	})
	m.playerState = player.StatePlaying

	nm, _ := m.Update(CoverLoadedMsg{URL: "https://example/cover.jpg", Img: img})
	m = nm.(Model)

	for range 4 {
		nm, _ = m.Update(playerTickMsg{})
		m = nm.(Model)
	}
	if m.coverSendN != 0 {
		t.Fatalf("expected the countdown to be spent, got %d", m.coverSendN)
	}
	frame := m.View()
	if !strings.Contains(frame, "\x1b_Ga=t,f=100,i=1337") {
		t.Error("first flushed frame must carry the transmit, or it places an image the terminal lacks")
	}

	for range 3 {
		nm, _ = m.Update(playerTickMsg{})
		m = nm.(Model)
	}
	if steady := m.View(); strings.Contains(steady, "\x1b_Ga=t,f=100,i=1337") {
		t.Error("re-transmitting resident artwork on every frame")
	} else if !strings.Contains(steady, "a=p,i=1337") {
		t.Error("resident image is no longer being placed")
	}
}

func TestLayoutGeometryDownloadsPage(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {120, 35}, {80, 24}} {
		w, h := size[0], size[1]
		m := worstCaseModel(t, w, h)
		m.switchPage(PageDownloads)
		checkPanelGeometry(t, m, w, h, "downloads page")
	}
}

func TestLayoutGeometryLyrics(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {90, 26}, {80, 24}} {
		w, h := size[0], size[1]
		for _, on := range []bool{false, true} {
			m := worstCaseModel(t, w, h)
			m.lyricsOn = on
			m.lyricsTrackID = "sZxzPcT1Meg"
			m.lyricsSynced = true
			for i := range 40 {
				m.lyricLines = append(m.lyricLines, lyrics.Line{
					Time: float64(i * 10),
					Text: "ラブ・ストーリーは突然に long lyric line to stress the width",
				})
			}
			label := "lyrics off"
			if on {
				label = "lyrics on"
			}
			checkPanelGeometry(t, m, w, h, label)

			qh, lh := m.rightPanelSplit()
			if !on || !m.lyricsFits() {
				if lh != 0 {
					t.Errorf("%dx%d %s: hidden lyrics still claim %d rows", w, h, label, lh)
				}
				if qh != m.panelHeight()-2 {
					t.Errorf("%dx%d %s: queue got %d rows, want the full column (%d)", w, h, label, qh, m.panelHeight()-2)
				}
			} else if qh+lh != m.panelHeight()-4 {
				t.Errorf("%dx%d %s: split sums to %d, want %d", w, h, label, qh+lh, m.panelHeight()-4)
			}
		}
	}
}

func TestNowPlayingOnEveryPage(t *testing.T) {
	pages := []struct {
		page Page
		name string
		want bool
	}{
		{PageStream, "stream", true},
		{PageFavorites, "favorites", true},
		{PageLibrary, "library", true},
		{PageHistory, "history", true},
		{PageSettings, "settings", false},
	}
	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {90, 26}} {
		w, h := size[0], size[1]
		for _, p := range pages {
			m := worstCaseModel(t, w, h)
			m.switchPage(p.page)
			m.npOn = true

			want := p.want && m.npFits()
			if got := m.npVisible(); got != want {
				t.Errorf("%dx%d %s: npVisible()=%v, want %v", w, h, p.name, got, want)
			}
			_, npH := m.leftPanelSplit()
			if want && npH == 0 {
				t.Errorf("%dx%d %s: panel is visible but got no rows", w, h, p.name)
			}
			if !want && npH != 0 {
				t.Errorf("%dx%d %s: panel claimed %d rows on a page that never shows it", w, h, p.name, npH)
			}
			checkPanelGeometry(t, m, w, h, "now-playing on "+p.name)
		}
	}
}

func TestCoverFollowsPlayback(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")

	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.playerState = player.StatePlaying
	m.coverImg = image.NewRGBA(image.Rect(0, 0, 64, 64))
	m.coverURL = "https://example/a.jpg"
	m.coverSendN = coverSendFrames

	m.switchPage(PageSettings)
	if !strings.Contains(m.View(), "\x1b_Ga=p") {
		t.Error("the settings page should still place the cover — the player bar is there too")
	}

	if !m.coverOnScreen() {
		t.Fatal("cover should be on screen before the stop")
	}
	nm, _ := m.Update(MprisCmdMsg{Cmd: mpris.CmdStop})
	m = nm.(Model)
	if m.coverClearN <= 0 {
		t.Fatal("stopping playback did not schedule the image delete")
	}
	if !strings.Contains(m.View(), coverart.KittyClear()) {
		t.Error("the frame after stopping does not carry the delete escape")
	}
}

func TestPlayerRowZonesInsideRow(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {100, 28}, {80, 24}} {
		w, h := size[0], size[1]
		m := worstCaseModel(t, w, h)
		m.playerState = player.StatePlaying
		m.duration = 200
		m.position = 60
		l := m.playerRowLayout()

		innerW := w - 6
		if m.playerCoverSlot() {
			innerW -= playerCoverCols + 2
		}
		if got := lipgloss.Width(l.controlsRow); got > innerW {
			t.Errorf("%dx%d: controls row is %d cells, inner width is %d", w, h, got, innerW)
		}
		if got := lipgloss.Width(l.progressRow); got > innerW {
			t.Errorf("%dx%d: progress row is %d cells, inner width is %d", w, h, got, innerW)
		}
		end := 3 + (w - 6)
		for _, z := range []struct {
			name string
			x    int
		}{
			{"prevEnd", l.prevEnd}, {"playEnd", l.playEnd}, {"transportEnd", l.transportEnd},
			{"barStart", l.barStart}, {"barEnd", l.barStart + l.barWidth},
			{"rightStart", l.rightStart}, {"volEnd", l.volEnd},
		} {
			if z.x < 3 || z.x > end {
				t.Errorf("%dx%d: zone %s at x=%d outside content [3,%d]", w, h, z.name, z.x, end)
			}
		}
		if !(l.prevEnd <= l.playEnd && l.playEnd <= l.transportEnd &&
			l.transportEnd <= l.rightStart &&
			l.rightStart <= l.autoEnd && l.autoEnd <= l.shuffleStart &&
			l.shuffleStart <= l.shuffleEnd && l.shuffleEnd <= l.repeatStart &&
			l.repeatEnd <= l.volStart && l.volStart < l.volEnd) {
			t.Errorf("%dx%d: zones out of order: %+v", w, h, l)
		}
	}
}

func TestAlbumArtFollowsTheAlbum(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")

	m := worstCaseModel(t, 150, 40)
	alb := ytmusic.Album{Title: "Skiptracing", Artist: "Mild High Club"}
	m.openAlbum = &alb
	m.albumTracks = m.results[:5]
	m.albumArtImg = image.NewRGBA(image.Rect(0, 0, 64, 64))
	m.albumArtURL = "https://example/album.jpg"
	m.albumArtSendN = coverSendFrames

	if !m.albumArtOnScreen() {
		t.Fatal("album art should be on screen with the album open")
	}
	if !strings.Contains(m.View(), "i=1338") {
		t.Error("the open album's frame carries no album-art escape")
	}

	nm, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(Model)
	if m.openAlbum != nil {
		t.Fatal("esc did not close the album")
	}
	if m.albumArtClearN <= 0 {
		t.Fatal("closing the album did not schedule the art delete")
	}
	if !strings.Contains(m.View(), coverart.KittyClearID(coverart.AlbumImageID)) {
		t.Error("the frame after closing does not carry the album-art delete")
	}
}

func TestAlbumArtAppearsOnLoad(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("KITTY_WINDOW_ID", "1")

	m := worstCaseModel(t, 150, 40)
	alb := ytmusic.Album{Title: "Homage", Artist: "Tesla"}
	m.openAlbum = &alb
	m.albumTracks = m.results[:5]

	nm, _ := m.Update(AlbumArtLoadedMsg{
		URL: "https://example/album.jpg",
		Img: image.NewRGBA(image.Rect(0, 0, 64, 64)),
		Seq: m.albumSeq,
	})
	m = nm.(Model)

	frame := m.View()
	if !strings.Contains(frame, "i=1338") {
		t.Fatal("the frame after the art arrived carries no album-art escape")
	}
	if strings.Contains(frame, coverart.KittyClearID(coverart.AlbumImageID)) {
		t.Error("the same frame deletes the image it just placed")
	}
}

func TestAlbumClickMatchesRow(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	alb := ytmusic.Album{Title: "Homage", Artist: "Tesla"}
	m.openAlbum = &alb
	m.albumTracks = m.results[:10]
	m.searchCursor, m.searchOffset = 0, 0

	lines := strings.Split(m.View(), "\n")
	for want := range 3 {
		marker := fmt.Sprintf("%02d. ", want+1)
		row := -1
		for i, l := range lines {
			if strings.Contains(l, marker) {
				row = i
				break
			}
		}
		if row < 0 {
			t.Fatalf("track %s not on screen", marker)
		}
		nm, _ := m.handleClick(10, row)
		if nm.searchCursor != want {
			t.Errorf("click on rendered row of track %d selected %d", want+1, nm.searchCursor)
		}
	}
}

func TestVolumeBarClickIsExact(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.queue.SetCurrentIndex(0)
	m.playerState = player.StatePlaying
	m.duration = 200
	l := m.playerRowLayout()
	if l.volBarCells == 0 {
		t.Fatal("full-width layout should carry a volume bar")
	}
	headCell := func(vol int) int {
		for i, r := range []rune(renderSeekBar(float64(vol), l.volBarCells)) {
			if r == '●' {
				return i
			}
		}
		return -1
	}
	for cell := 0; cell < l.volBarCells; cell++ {
		nm, _ := m.handlePlayerRowClick(l.volBarStart+cell, false)
		if got := headCell(nm.volume); got != cell {
			t.Errorf("click on cell %d set volume %d, whose playhead sits on cell %d", cell, nm.volume, got)
		}
	}
	nm, _ := m.handlePlayerRowClick(l.volBarStart, false)
	if nm.volume != 0 {
		t.Errorf("click on the first cell set volume %d, want 0", nm.volume)
	}
	nm, _ = m.handlePlayerRowClick(l.volBarEnd-1, false)
	if nm.volume != 100 {
		t.Errorf("click on the last cell set volume %d, want 100", nm.volume)
	}
	before := nm.volume
	nm, _ = nm.handlePlayerRowClick(l.volBarEnd+1, false)
	if nm.volume != before {
		t.Errorf("click on the percentage text changed the volume")
	}
}

func TestModeClicksHitTheirOwnLabel(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	l := m.playerRowLayout()

	auto, shuf := m.settings.AutoplayEnabled, m.queue.IsShuffle()
	m.handlePlayerRowClick(l.rightStart, false)
	if m.settings.AutoplayEnabled == auto {
		t.Errorf("click at the start of the right cluster did not toggle autoplay")
	}
	if m.queue.IsShuffle() != shuf {
		t.Errorf("click on the autoplay label toggled shuffle")
	}

	auto, shuf = m.settings.AutoplayEnabled, m.queue.IsShuffle()
	m.handlePlayerRowClick(l.shuffleEnd-1, false)
	if m.queue.IsShuffle() == shuf {
		t.Errorf("click on the shuffle label did not toggle shuffle")
	}
	if m.settings.AutoplayEnabled != auto {
		t.Errorf("click on the shuffle label toggled autoplay")
	}
}

func TestAutoplayKeyIsItsOwn(t *testing.T) {
	m := worstCaseModel(t, 150, 40)

	auto := m.settings.AutoplayEnabled
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = nm.(Model)
	if m.settings.AutoplayEnabled == auto {
		t.Errorf("[c] did not toggle autoplay")
	}

	m.openAlbum = &ytmusic.Album{Title: "Test"}
	m.albumTracks = []search.Result{{Title: "One", Uploader: "Someone"}}
	auto, before := m.settings.AutoplayEnabled, m.queue.Len()
	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = nm.(Model)
	if m.queue.Len() != before+1 {
		t.Errorf("[a] over an open album queued %d tracks, want 1", m.queue.Len()-before)
	}
	if m.settings.AutoplayEnabled != auto {
		t.Errorf("[a] toggled autoplay")
	}
}

func TestDownloadJumpsToDownloadsPage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	m := worstCaseModel(t, 150, 40)
	m.results[0].URL = "https://music.youtube.com/watch?v=m9SMT5ipbxk"
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = nm.(Model)
	if m.activePage != PageDownloads {
		t.Errorf("x left the user on page %v, want the downloads page", m.activePage)
	}
	if m.downloader == nil || len(m.downloader.Jobs()) == 0 {
		t.Fatal("x queued nothing")
	}
	m.downloader.Close()
	for range 100 {
		if st := m.downloader.Jobs()[0].Status; st != 0 && m.downloader.Jobs()[0].Progress == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHintsToggleKeepsGeometry(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {80, 24}} {
		w, h := size[0], size[1]
		for _, show := range []bool{true, false} {
			m := worstCaseModel(t, w, h)
			m.settings.ShowHints = show
			m.queue.SetCurrentIndex(0)
			m.playerState = player.StatePlaying
			m.duration = 200
			label := "hints on"
			if !show {
				label = "hints off"
			}
			checkPanelGeometry(t, m, w, h, label)

			l := m.playerRowLayout()
			end := 3 + (w - 6)
			for _, z := range [][2]int{{l.prevEnd, l.playEnd}, {l.playEnd, l.transportEnd},
				{l.barStart, l.barStart + l.barWidth}, {l.rightStart, l.volEnd}} {
				if z[0] < 3 || z[1] > end || z[0] > z[1] {
					t.Errorf("%dx%d %s: zone [%d,%d] outside content [3,%d]", w, h, label, z[0], z[1], end)
				}
			}
		}
	}
}

func TestDownloadFromQueueOnEveryPage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	for _, page := range []Page{PageStream, PageFavorites, PageLibrary, PageHistory, PageDownloads} {
		m := worstCaseModel(t, 150, 40)
		m.switchPage(page)
		m.activePanel = PanelQueue
		m.queue.Clear()
		m.queue.Add(queue.Track{
			ID: "m9SMT5ipbxk", Title: "Some Song", Artist: "Someone",
			URL: "https://music.youtube.com/watch?v=m9SMT5ipbxk",
		})
		m.queueCursor = 0

		nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
		got := nm.(Model)
		if got.downloader == nil {
			t.Errorf("%v: x on the queue started no download", page)
			continue
		}
		if len(got.downloader.Jobs()) == 0 {
			t.Errorf("%v: x on the queue queued no job", page)
		}
	}

	m := worstCaseModel(t, 150, 40)
	m.switchPage(PageSettings)
	m.activePanel = PanelQueue
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if got := nm.(Model); got.downloader != nil && len(got.downloader.Jobs()) > 0 {
		t.Errorf("x on the settings page queued a download")
	}
}

func TestPaneTogglesPersist(t *testing.T) {
	press := func(m Model, k rune) Model {
		nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
		if cmd == nil {
			t.Errorf("[%c] returned no command, so nothing was saved", k)
		}
		return nm.(Model)
	}

	for _, empty := range []bool{false, true} {
		m := worstCaseModel(t, 150, 44)
		if empty {
			m.queue.Clear()
		}
		m.npOn, m.lyricsOn = true, true
		m.settings.VisualizerOn, m.settings.LyricsOn = true, true

		m = press(m, 'v')
		if m.settings.VisualizerOn != m.npOn || m.npOn {
			t.Errorf("empty=%v: [v] left settings=%v flag=%v, want both false",
				empty, m.settings.VisualizerOn, m.npOn)
		}
		m = press(m, 'v')
		if m.settings.VisualizerOn != m.npOn || !m.npOn {
			t.Errorf("empty=%v: [v] again left settings=%v flag=%v, want both true",
				empty, m.settings.VisualizerOn, m.npOn)
		}

		m = press(m, 'y')
		if m.settings.LyricsOn != m.lyricsOn || m.lyricsOn {
			t.Errorf("empty=%v: [y] left settings=%v flag=%v, want both false",
				empty, m.settings.LyricsOn, m.lyricsOn)
		}
		m = press(m, 'y')
		if m.settings.LyricsOn != m.lyricsOn || !m.lyricsOn {
			t.Errorf("empty=%v: [y] again left settings=%v flag=%v, want both true",
				empty, m.settings.LyricsOn, m.lyricsOn)
		}
	}
}

func TestUnplayableTracksStopRatherThanRaceThroughTheQueue(t *testing.T) {
	failed := SongEndedMsg{Natural: false}

	m := worstCaseModel(t, 150, 40)
	before := m.queue.Len()

	for i := 1; i < maxFailedInARow; i++ {
		nm, _ := m.handleSongEnded(failed)
		m = nm.(Model)
		if m.failedInARow != i {
			t.Fatalf("after %d failures the counter is %d", i, m.failedInARow)
		}
	}
	if m.queue.Len() != before {
		t.Errorf("skipping removed tracks from the queue")
	}

	nm, cmd := m.handleSongEnded(failed)
	m = nm.(Model)
	if cmd != nil {
		t.Errorf("crossing the threshold still queued more work")
	}
	if m.playerState != player.StateStopped {
		t.Errorf("player state is %v, want stopped", m.playerState)
	}
	if !strings.Contains(m.statusMessage, "yt-dlp") {
		t.Errorf("status %q does not name the usual cause", m.statusMessage)
	}
	if m.failedInARow != 0 {
		t.Errorf("the counter was not reset for the next attempt")
	}
}

func TestNaturalEndClearsTheFailureRun(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	for range maxFailedInARow - 1 {
		nm, _ := m.handleSongEnded(SongEndedMsg{Natural: false})
		m = nm.(Model)
	}
	nm, _ := m.handleSongEnded(SongEndedMsg{Natural: true})
	m = nm.(Model)
	if m.failedInARow != 0 {
		t.Fatalf("a natural end left the counter at %d", m.failedInARow)
	}
	nm, _ = m.handleSongEnded(SongEndedMsg{Natural: false})
	if got := nm.(Model); got.failedInARow != 1 {
		t.Errorf("counter is %d after one failure past a good track, want 1", got.failedInARow)
	}
}

func TestCopyLinkFindsTheSelectedTrack(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	m := worstCaseModel(t, 150, 40)
	m.activePanel = PanelQueue
	m.queue.Clear()
	m.queue.Add(queue.Track{ID: "m9SMT5ipbxk", Title: "Some Song", Artist: "Someone"})
	m.queueCursor = 0

	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	m = nm.(Model)
	if !strings.Contains(m.statusMessage, "clipboard") {
		t.Errorf("status %q does not explain the missing clipboard tool", m.statusMessage)
	}

	m.queue.Clear()
	m.queue.Add(queue.Track{ID: "/home/me/Music/song.m4a", Title: "Local File"})
	m.queueCursor = 0
	m.copyLinkAction()
	if !strings.Contains(m.statusMessage, "No link") {
		t.Errorf("a local file reported %q, want it to say there is no link", m.statusMessage)
	}

	m.switchPage(PageSettings)
	m.copyLinkAction()
	if !strings.Contains(m.statusMessage, "Nothing selected") {
		t.Errorf("settings page reported %q", m.statusMessage)
	}
}

func artistModel(t *testing.T, w, h int, showAlbums bool) Model {
	t.Helper()
	m := worstCaseModel(t, w, h)
	long := "小田和正 Kazumasa Oda and the Very Long Artist Name Orchestra"
	a := ytmusic.ArtistPage{
		BrowseID: "UCRr1xG_2WIDs18a6cIiCxeA", Name: long, Subscribers: "7.17M",
	}
	for range 20 {
		a.Albums = append(a.Albums, ytmusic.Album{
			BrowseID: "MPREb_x", Title: "ラブ・ストーリーは突然に - " + long, Artist: long, Year: "2015",
		})
	}
	m.openArtist = &a
	m.albums = a.Albums
	m.artistShowsAlbums = showAlbums
	m.albumMode = showAlbums
	if !showAlbums {
		for range 100 {
			m.artistSongs = append(m.artistSongs, search.Result{
				ID: "sZxzPcT1Meg", Title: "ラブ・ストーリーは突然に - " + long,
				Uploader: long, Duration: 214,
			})
		}
	}
	return m
}

func TestLayoutGeometryArtist(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {150, 40}, {120, 35}, {90, 26}, {80, 24}} {
		w, h := size[0], size[1]
		for _, albums := range []bool{false, true} {
			label := "artist top songs"
			if albums {
				label = "artist releases"
			}
			m := artistModel(t, w, h, albums)
			checkPanelGeometry(t, m, w, h, label)

			m.albumArtImg = image.NewRGBA(image.Rect(0, 0, 544, 544))
			m.albumArtURL = "https://example/artist.jpg"
			checkPanelGeometry(t, m, w, h, label+" with art")
		}
	}
}

func TestArtistListSourceFollowsTheMode(t *testing.T) {
	m := artistModel(t, 150, 40, false)
	if !m.streamShowsTracks() {
		t.Error("songs mode does not read the track list")
	}
	if got, want := m.streamListLen(), len(m.artistSongs); got != want {
		t.Errorf("songs mode lists %d rows, want %d", got, want)
	}

	m = artistModel(t, 150, 40, true)
	if m.streamShowsTracks() {
		t.Error("releases mode still reads the track list")
	}
	if got, want := m.streamListLen(), len(m.streamAlbums()); got != want {
		t.Errorf("releases mode lists %d rows, want %d", got, want)
	}
}

func TestArtistKeyNeedsAnArtistID(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.activePanel = PanelQueue
	m.queue.Clear()
	m.queue.Add(queue.Track{ID: "local", Title: "A File", Artist: "Someone"})
	m.queueCursor = 0

	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	got := nm.(Model)
	if cmd != nil {
		t.Error("a track with no artist id still fired a fetch")
	}
	if !strings.Contains(got.statusMessage, "No artist page") {
		t.Errorf("status %q does not explain why nothing opened", got.statusMessage)
	}

	m.queue.Clear()
	m.queue.Add(queue.Track{ID: "m9SMT5ipbxk", Title: "A Song", Artist: "Someone",
		ArtistBrowseID: "UCRr1xG_2WIDs18a6cIiCxeA"})
	m.queueCursor = 0
	nm, cmd = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd == nil {
		t.Error("a track with an artist id did not fire a fetch")
	}
	if got := nm.(Model); !got.isLoadingArtist {
		t.Error("the loading flag was not set")
	}
}

func TestArtistSwitchAndBack(t *testing.T) {
	m := artistModel(t, 150, 40, false)
	press := func(m Model, k rune) Model {
		nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
		return nm.(Model)
	}

	m = press(m, 'A')
	if !m.artistShowsAlbums || m.streamShowsTracks() {
		t.Error("A did not switch to releases")
	}
	m = press(m, 'A')
	if m.artistShowsAlbums || !m.streamShowsTracks() {
		t.Error("A did not switch back to songs")
	}

	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(Model)
	if m.openArtist != nil {
		t.Error("esc did not leave the artist page")
	}
	if m.albumMode {
		t.Error("esc left the search in album mode")
	}
	if m.streamShowsTracks() {
		t.Error("esc left the list reading the artist's tracks")
	}
}

func TestArtistSongsAreActionable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	build := func() Model {
		m := artistModel(t, 150, 40, false)
		m.artistSongs = []search.Result{{
			ID: "m9SMT5ipbxk", Title: "A Song", Uploader: "Someone", Duration: 200,
			URL: "https://music.youtube.com/watch?v=m9SMT5ipbxk", ArtistBrowseID: "UCxxxxxxxxxxxxxxxxxxxxxx",
		}}
		m.activePanel = PanelSearch
		m.searchCursor = 0
		return m
	}

	m := build()
	before := m.queue.Len()
	nm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if got := nm.(Model); got.queue.Len() != before+1 {
		t.Errorf("enter queued %d tracks from the artist page, want 1", got.queue.Len()-before)
	}

	m = build()
	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	got := nm.(Model)
	if got.downloader == nil || len(got.downloader.Jobs()) == 0 {
		t.Error("x queued no download from the artist page")
	}

	m = build()
	m.copyLinkAction()
	if strings.Contains(m.statusMessage, "Nothing selected") {
		t.Errorf("u saw an empty list: %q", m.statusMessage)
	}
}

func TestArtistScrollFollowsTheCursor(t *testing.T) {
	for _, showAlbums := range []bool{false, true} {
		label := "top songs"
		if showAlbums {
			label = "releases"
		}
		m := artistModel(t, 150, 40, showAlbums)
		m.activePanel = PanelSearch

		n := m.streamListLen()
		if n < 10 {
			t.Fatalf("%s: only %d rows to scroll through", label, n)
		}
		vis := m.visibleItems()
		if vis < 1 || vis >= n {
			t.Fatalf("%s: %d visible of %d rows makes the test meaningless", label, vis, n)
		}

		for i := 0; i < n-1; i++ {
			m.searchCursor++
			m.clampSearchOffset()
		}
		if m.searchOffset == 0 {
			t.Errorf("%s: cursor walked to row %d of %d and the view never scrolled",
				label, m.searchCursor, n)
		}
		if m.searchCursor < m.searchOffset || m.searchCursor >= m.searchOffset+vis {
			t.Errorf("%s: cursor %d is outside the visible window [%d,%d)",
				label, m.searchCursor, m.searchOffset, m.searchOffset+vis)
		}

		if showAlbums {
			m.openArtist.Albums[n-1].Title = "LAST-RELEASE"
			if !strings.Contains(m.View(), "LAST-RELEASE") {
				t.Errorf("%s: the last release is not on screen after scrolling to it", label)
			}
		} else {
			m.artistSongs[n-1].Title = "LAST-SONG"
			if !strings.Contains(m.View(), "LAST-SONG") {
				t.Errorf("%s: the last song is not on screen after scrolling to it", label)
			}
		}
	}
}

func TestArtistFilterNarrowsBothLists(t *testing.T) {
	m := artistModel(t, 150, 40, false)
	m.artistSongs = []search.Result{
		{ID: "a", Title: "Around the World", Uploader: "Daft Punk"},
		{ID: "b", Title: "Get Lucky", Uploader: "Daft Punk"},
		{ID: "c", Title: "Harder Better Faster", Uploader: "Daft Punk"},
	}
	m.openArtist.Albums = []ytmusic.Album{
		{BrowseID: "MPREb_1", Title: "Discovery", Year: "2001"},
		{BrowseID: "MPREb_2", Title: "Homework", Year: "1997"},
		{BrowseID: "MPREb_3", Title: "Random Access Memories", Year: "2013"},
	}
	art, url := m.albumArtImg, m.albumArtURL

	if got := m.streamListLen(); got != 3 {
		t.Fatalf("unfiltered songs: %d, want 3", got)
	}
	m.searchInput.SetValue("lucky")
	if got := m.streamListLen(); got != 1 {
		t.Errorf("filtering songs for %q gave %d rows, want 1", "lucky", got)
	}
	if got := m.streamTracks(); len(got) == 1 && got[0].Title != "Get Lucky" {
		t.Errorf("filtered to %q, want Get Lucky", got[0].Title)
	}

	m.artistShowsAlbums = true
	m.albumMode = true
	m.searchInput.SetValue("home")
	if got := m.streamListLen(); got != 1 {
		t.Errorf("filtering releases for %q gave %d rows, want 1", "home", got)
	}

	m.searchInput.SetValue("zzzznothing")
	if got := m.streamListLen(); got != 0 {
		t.Errorf("a filter matching nothing left %d rows", got)
	}
	frame := m.View()
	if !strings.Contains(frame, m.openArtist.Name) {
		t.Error("filtering dropped the artist's header")
	}
	if m.albumArtImg != art || m.albumArtURL != url {
		t.Error("filtering disturbed the cover")
	}

	m.openArtist = nil
	if m.artistFilter() != "" {
		t.Error("the filter leaked off the artist page")
	}
}

func TestEnterOnArtistFilterKeepsThePage(t *testing.T) {
	m := artistModel(t, 150, 40, false)
	m.artistSongs = []search.Result{
		{ID: "a", Title: "Around the World"},
		{ID: "b", Title: "Get Lucky"},
		{ID: "c", Title: "Harder Better"},
	}
	m.results = []search.Result{{ID: "z", Title: "Some Earlier Result"}}
	m.searchFocused = true
	m.searchInput.Focus()
	m.searchInput.SetValue("lucky")
	if got := m.streamListLen(); got != 1 {
		t.Fatalf("the filter left %d rows, want 1", got)
	}

	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = nm.(Model)
	if cmd != nil {
		t.Error("enter fired a command — a search would replace the artist's list")
	}
	if m.openArtist == nil {
		t.Fatal("enter left the artist page")
	}
	if got := m.streamListLen(); got != 1 {
		t.Errorf("enter left %d rows, want the filter's 1", got)
	}
	if m.searchFocused {
		t.Error("enter did not move focus to the list")
	}
	if len(m.results) != 1 {
		t.Errorf("enter disturbed the results underneath: %d", len(m.results))
	}

	nm, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(Model)
	if m.openArtist != nil {
		t.Fatal("esc did not leave the artist page")
	}
	if v := m.searchInput.Value(); v != "" {
		t.Errorf("the box came back holding %q", v)
	}
	if got := m.streamListLen(); got != len(m.results) {
		t.Errorf("after leaving, the list shows %d rows but results hold %d", got, len(m.results))
	}
}

func isolateUserDirs(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
}
