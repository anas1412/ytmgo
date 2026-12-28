package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ytmgo/internal/clipboard"

	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	"ytmgo/internal/settings"
	"ytmgo/internal/visualizer"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) enqueueAndMaybePlay(t queue.Track) tea.Cmd {
	m.autoplayFired = false
	at := m.queue.AddNext(t)
	cmds := []tea.Cmd{saveQueueCmd(m.db, m.queue)}
	if m.playerState == player.StateStopped {
		m.queue.SetCurrentIndex(at)
		m.queueCursor = m.queuePlaceOf(m.queue.CurrentIndex())
		m.clampQueueOffset()
		if playCmd := m.resolveAndPlayCmd(t); playCmd != nil {
			cmds = append(cmds, playCmd)
			return tea.Batch(cmds...)
		}
	}
	m.setStatus("Added to queue: " + t.Title)
	return tea.Batch(cmds...)
}

func (m *Model) queueAll(list []search.Result) tea.Cmd {
	ts := make([]queue.Track, len(list))
	for i, r := range list {
		ts[i] = m.resolveTrack(r)
	}
	return m.queueTracks(ts)
}

func (m *Model) downloadAll(ts []queue.Track) tea.Cmd {
	m.ensureDownloader()
	queued := 0
	for _, t := range ts {
		if t.URL == "" || t.Downloaded || m.downloader.HasPendingJob(t.ID) {
			continue
		}
		m.downloader.Enqueue(t.ID, t.Title, t.Artist, t.URL, m.downloadDir(), t.CoverURL)
		queued++
	}
	if queued == 0 {
		m.setStatus("Nothing new to download")
		return nil
	}
	m.switchPage(PageDownloads)
	m.setStatus(fmt.Sprintf("Downloading %d track(s)", queued))
	return downloadCmd(m.downloader)
}

func (m *Model) queueTracks(ts []queue.Track) tea.Cmd {
	var cmd tea.Cmd
	for i, t := range ts {
		if i == 0 {
			cmd = m.enqueueAndMaybePlay(t)
			continue
		}
		m.queue.AddNext(t)
	}
	return tea.Batch(cmd, saveQueueCmd(m.db, m.queue))
}

func (m *Model) activateSelection() tea.Cmd {
	if m.activePanel == PanelQueue {
		if playCmd := m.playSelectedQueueItem(); playCmd != nil {
			return tea.Batch(playCmd, saveQueueCmd(m.db, m.queue))
		}
		return nil
	}

	switch m.activePage {
	case PageFavorites:
		if m.favTab != favSongs {
			return m.openSavedSelected()
		}
		if len(m.favorites) > 0 && m.favCursor >= 0 && m.favCursor < len(m.favorites) {
			return m.enqueueAndMaybePlay(m.favorites[m.favCursor])
		}
	case PageLibrary:
		tracks := m.filteredLibrary()
		if len(tracks) > 0 && m.libraryCursor >= 0 && m.libraryCursor < len(tracks) {
			return m.enqueueAndMaybePlay(tracks[m.libraryCursor])
		}
	case PagePlaylists:
		if m.plOpen == nil {
			m.openPlaylist()
		} else if m.plCursor < len(m.plOpen.Tracks) {
			return m.enqueueAndMaybePlay(m.plOpen.Tracks[m.plCursor])
		}
	case PageHistory:
		if len(m.history) > 0 && m.historyCursor >= 0 && m.historyCursor < len(m.history) {
			return m.enqueueAndMaybePlay(historyEntryTrack(m.history[m.historyCursor]))
		}
	case PageStream:
		if m.openAlbum == nil && m.albumMode {
			if albums := m.streamAlbums(); len(albums) > 0 && m.searchCursor >= 0 && m.searchCursor < len(albums) {
				a := albums[m.searchCursor]
				m.isLoadingAlbum = true
				m.albumSeq++
				m.albumCoverURL = a.CoverURL
				m.setStatus("Opening " + a.Title + "…")
				m.saveBrowseRestore()
				return openAlbumCmd(a, m.albumSeq)
			}
			return nil
		}
		list := m.results
		if m.streamShowsTracks() {
			list = m.streamTracks()
		}
		if len(list) > 0 && m.searchCursor >= 0 && m.searchCursor < len(list) {
			r := list[m.searchCursor]
			t := m.resolveTrack(r)
			cmds := []tea.Cmd{m.enqueueAndMaybePlay(t)}
			if m.settings.PlaybackMode == settings.PlaybackOffline ||
				(m.settings.PlaybackMode == settings.PlaybackHybrid && !t.Downloaded) {
				m.ensureDownloader()
				m.downloader.Enqueue(t.ID, t.Title, r.Uploader, t.URL, m.downloadDir(), r.CoverURL)
				cmds = append(cmds, downloadCmd(m.downloader))
			}
			return tea.Batch(cmds...)
		}
		return nil

	}
	return nil
}

func (m Model) npVisible() bool {
	return m.npOn && m.activePage != PageSettings && m.npFits()
}

func (m Model) coverOnScreen() bool {
	return m.playerCoverSlot() && m.coverImg != nil
}

func (m Model) albumArtOnScreen() bool {
	if m.isLoadingAlbum || m.isLoadingArtist {
		return false
	}
	return m.activePage == PageStream && (m.openAlbum != nil || m.openArtist != nil) && m.albumArtImg != nil
}

func (m *Model) syncNowPlaying(wasVisible bool) tea.Cmd {
	if m.npVisible() == wasVisible {
		return nil
	}
	if !m.npVisible() {
		if m.viz != nil {
			m.viz.Close()
			m.viz = nil
			m.vizFrame = nil
		}
		return nil
	}
	if !visualizer.Available() {
		m.setStatus("Spectrum needs cava —  " + visualizer.InstallHint())
		return nil
	}
	v, err := visualizer.Start(m.vizBars())
	if err != nil {
		m.setStatus("Spectrum unavailable: " + err.Error())
		return nil
	}
	m.viz = v
	return vizFrameCmd(m.viz)
}

func (m *Model) leaveAlbumView() tea.Cmd {
	if m.openAlbum == nil && !m.isLoadingAlbum && m.albumCoverURL == "" {
		return nil
	}
	m.openAlbum = nil
	m.albumTracks = nil
	if m.isLoadingAlbum {
		m.albumSeq++
		m.isLoadingAlbum = false
	}
	m.albumCoverURL = ""
	return m.refreshCoverCmd()
}

func (m *Model) nextTrack() tea.Cmd {
	if m.queue.Len() == 0 {
		return nil
	}
	if _, ok := m.queue.Skip(); !ok {
		return nil
	}
	m.queueCursor = m.queuePlaceOf(m.queue.CurrentIndex())
	if playCmd := m.playSelectedQueueItem(); playCmd != nil {
		return tea.Batch(playCmd, saveQueueCmd(m.db, m.queue))
	}
	return saveQueueCmd(m.db, m.queue)
}

func (m *Model) prevTrack() tea.Cmd {
	if m.queue.Len() == 0 {
		return nil
	}
	if m.position > 3 {
		oldPos := m.position
		m.position = 0
		if m.player != nil {
			m.player.Seek(-oldPos)
		}
		m.setStatus("Restarting")
		return nil
	}
	if _, ok := m.queue.Prev(); !ok {
		return nil
	}
	m.queueCursor = m.queuePlaceOf(m.queue.CurrentIndex())
	if playCmd := m.playSelectedQueueItem(); playCmd != nil {
		return tea.Batch(playCmd, saveQueueCmd(m.db, m.queue))
	}
	return saveQueueCmd(m.db, m.queue)
}

func (m *Model) togglePlayPause() tea.Cmd {
	if m.player != nil {
		m.player.Pause()
		m.playerState = m.player.State()
	} else {
		if m.playerState == player.StatePlaying {
			m.playerState = player.StatePaused
		} else {
			m.playerState = player.StatePlaying
		}
	}
	m.lastPositionAt = time.Now()
	m.updatePresence()
	if m.playerState == player.StatePlaying && !m.playerTicking {
		m.playerTicking = true
		return playerTickCmd()
	}
	return nil
}

func (m *Model) resumePlayerTick() tea.Cmd {
	if m.playerState != player.StatePlaying || m.playerTicking || m.vizDrivesRedraw() {
		return nil
	}
	m.playerTicking = true
	return playerTickCmd()
}

func (m *Model) toggleAutoplayAction() tea.Cmd {
	m.settings.AutoplayEnabled = !m.settings.AutoplayEnabled
	if m.settings.AutoplayEnabled {
		m.setStatus("Autoplay: ON")
	} else {
		m.setStatus("Autoplay: OFF")
	}
	return saveSettingsCmd(m.db, m.settings)
}

func (m *Model) toggleShuffleAction() tea.Cmd {
	m.queue.ToggleShuffle()
	if m.queue.IsShuffle() {
		m.setStatus("Shuffle: ON")
	} else {
		m.setStatus("Shuffle: OFF")
	}
	m.updateMPRIS()
	return saveQueueCmd(m.db, m.queue)
}

func (m *Model) cycleRepeatAction() tea.Cmd {
	if !m.queue.IsRepeat() && !m.queue.IsRepeatAll() {
		m.queue.ToggleRepeat()
		m.setStatus("Repeat: ONE")
	} else if m.queue.IsRepeat() {
		m.queue.ToggleRepeat()
		m.queue.ToggleRepeatAll()
		m.setStatus("Repeat: ALL")
	} else {
		m.queue.ToggleRepeatAll()
		m.setStatus("Repeat: OFF")
	}
	m.updateMPRIS()
	return saveQueueCmd(m.db, m.queue)
}

func (m *Model) selectedTrack() (queue.Track, bool) {
	switch {
	case m.activePage == PageSettings:
		return queue.Track{}, false

	case m.activePanel == PanelQueue && m.queue.Len() > 0:
		if idx := m.selectedQueueIndex(); idx >= 0 {
			return m.queue.Tracks()[idx], true
		}

	case m.activePage == PageFavorites && m.favTab == favSongs:
		if m.favCursor >= 0 && m.favCursor < len(m.favorites) {
			return m.favorites[m.favCursor], true
		}

	case m.activePage == PagePlaylists:
		if m.plOpen != nil && m.plCursor < len(m.plOpen.Tracks) {
			return m.plOpen.Tracks[m.plCursor], true
		}

	case m.activePage == PageHistory:
		if m.historyCursor >= 0 && m.historyCursor < len(m.history) {
			return historyEntryTrack(m.history[m.historyCursor]), true
		}

	case m.activePage == PageLibrary:
		tracks := m.filteredLibrary()
		if m.libraryCursor >= 0 && m.libraryCursor < len(tracks) {
			return tracks[m.libraryCursor], true
		}

	default:
		list := m.results
		if m.streamShowsTracks() {
			list = m.streamTracks()
		}
		if m.searchCursor >= 0 && m.searchCursor < len(list) {
			return m.resolveTrack(list[m.searchCursor]), true
		}
	}
	return queue.Track{}, false
}

func (m *Model) copyLinkAction() tea.Cmd {
	t, ok := m.selectedTrack()
	if !ok {
		m.setStatus("Nothing selected to copy")
		return nil
	}
	if !ytmusic.IsVideoID(t.ID) {
		m.setStatus("No link for " + t.Title)
		return nil
	}
	url := ytmusic.ShareURL(t.ID, m.settings.CopyMusicLinks)
	if err := clipboard.Copy(url); err != nil {
		if errors.Is(err, clipboard.ErrNoTool) {
			m.setStatus("No clipboard tool — " + clipboard.InstallHint())
		} else {
			m.setStatus("Copy failed: " + err.Error())
		}
		return nil
	}
	m.setStatus("Copied link: " + url)
	return nil
}

func (m *Model) openAlbumOfSelected() tea.Cmd {
	t, ok := m.selectedTrack()
	if !ok {
		m.setStatus("Nothing selected")
		return nil
	}
	if t.AlbumBrowseID == "" {
		name := albumLabel(t.Album)
		if name == "" {
			name = t.Title
		}
		m.setStatus("No album page for " + name)
		return nil
	}
	m.isLoadingAlbum = true
	m.albumSeq++
	m.albumCoverURL = t.CoverURL
	m.saveBrowseRestore()
	name := albumLabel(t.Album)
	if name == "" {
		name = "album"
	}
	m.browseLoadingName = name
	m.setStatus("Opening " + name + "…")
	return openAlbumCmd(ytmusic.Album{BrowseID: t.AlbumBrowseID}, m.albumSeq)
}

func albumLabel(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasSuffix(t, " plays") || strings.HasSuffix(t, " views") {
		return ""
	}
	return t
}

func (m Model) browsingHere() bool {
	return m.activePage == PageStream && m.activePanel == PanelSearch
}

func (m *Model) openArtistOfSelected() tea.Cmd {
	t, ok := m.selectedTrack()
	if !ok {
		m.setStatus("Nothing selected")
		return nil
	}
	who := t.Artist
	if who == "" {
		who = t.Title
	}
	if t.ArtistBrowseID == "" && t.AlbumBrowseID == "" {
		m.setStatus("No artist page for " + who)
		return nil
	}
	m.isLoadingArtist = true
	m.artistSeq++
	m.browseLoadingName = who
	m.setStatus("Opening " + who + "…")
	m.saveBrowseRestore()
	if t.ArtistBrowseID == "" {
		return artistViaAlbumCmd(t.AlbumBrowseID, m.artistSeq)
	}
	return openArtistCmd(t.ArtistBrowseID, m.artistSeq)
}

func (m *Model) cancelBrowseLoad() tea.Cmd {
	var cmd tea.Cmd
	if m.isLoadingAlbum {
		cmd = m.leaveAlbumView()
	}
	if m.isLoadingArtist {
		m.artistSeq++
		m.isLoadingArtist = false
	}
	m.browseLoadingName = ""
	return cmd
}

func (m *Model) leaveArtistView() {
	m.openArtist = nil
	m.artistShowsAlbums = false
	if m.isLoadingArtist {
		m.artistSeq++
		m.isLoadingArtist = false
	}
}
