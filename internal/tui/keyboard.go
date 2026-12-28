package tui

import (
	"fmt"

	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	ver "ytmgo/internal/version"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searchFocused {
		switch msg.String() {
		case "esc":
			m.searchFocused = false
			m.searchInput.Blur()
			m.activePanel = PanelSearch
			return m, nil
		case "enter":
			m.searchFocused = false
			m.searchInput.Blur()
			m.activePanel = PanelSearch
			if m.openArtist != nil && m.openAlbum == nil {
				return m, nil
			}
			query := m.searchInput.Value()
			if m.activePage == PageLibrary {
				return m, nil
			}
			if query != "" {
				m.recsSeq++
				m.showingRecommendations = false
				m.isSearching = true
				m.err = nil
				m.resetStreamCursor()
				m.results = nil
				if ref, ok := search.ParsePlaylist(query); ok {
					m.setStatus("Fetching playlist…")
					return m, playlistCmd(ref)
				}
				return m, searchCmd(query, m.settings.SearchLimit)
			}
			if !m.showingRecommendations {
				return m, m.showRecommendations()
			}
			return m, nil
		case "tab":
			m.searchFocused = false
			m.searchInput.Blur()
			m.activePanel = PanelSearch
			return m, nil
		}
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		if m.activePage == PageLibrary {
			m.clampLibraryOffset()
		}
		if m.openArtist != nil && m.openAlbum == nil {
			if n := m.streamListLen(); m.searchCursor >= n {
				m.searchCursor = max(0, n-1)
			}
			m.clampSearchOffset()
			return m, cmd
		}
		if m.activePage == PageStream && !m.showingRecommendations && m.searchInput.Value() == "" {
			return m, tea.Batch(cmd, m.showRecommendations())
		}
		return m, cmd
	}

	if m.pickingFolder {
		return m.handlePickerKey(msg)
	}
	if m.plPick != nil {
		return m.handlePlPickKey(msg)
	}

	if m.settingsEditField {
		switch msg.String() {
		case "esc":
			m.settingsEditField = false
			m.settingsEditInput.Blur()
			return m, nil
		case "enter":
		default:
			var cmd tea.Cmd
			m.settingsEditInput, cmd = m.settingsEditInput.Update(msg)
			return m, cmd
		}
	}

	if handled, cmd := m.handleGlobalKey(msg); handled {
		return m, cmd
	}

	if m.isConfirming() {
		key := msg.String()
		confirmed := key == "enter"
		switch {
		case key == "ctrl+c":
			m.quitting = true
			m.Shutdown()
			return m, tea.Quit
		case confirmed:
			return m.executeConfirmedAction()
		case key == "esc":
			m.clearConfirm()
			m.setStatus("Cancelled")
			return m, nil
		case key == "1" || key == "2" || key == "3":
			m.clearConfirm()
		default:
			return m, nil
		}
	}

	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		m.Shutdown()
		return m, tea.Quit

	case "q":
		if !m.isConfirming() {
			action := lipgloss.NewStyle().Foreground(colorText).Bold(true).Render("Quit ytmgo?")
			m.startConfirm(confirmQuit, "")
			m.setStatus(confirmStatus(action, ""))
		}
		return m, nil

	case "?":
		m.switchPage(PageSettings)
		return m, nil

	case "tab":
		switch m.activePage {
		case PageSettings:
			return m, nil
		case PageFavorites, PageLibrary, PageHistory, PagePlaylists:
			if m.searchFocused {
				m.searchFocused = false
				m.searchInput.Blur()
				m.activePanel = PanelSearch
			} else if m.activePanel == PanelSearch {
				m.activePanel = PanelQueue
			} else {
				m.activePanel = PanelSearch
				m.searchFocused = true
				m.searchInput.Focus()
			}
		default:
			if m.searchFocused {
				m.searchFocused = false
				m.searchInput.Blur()
				m.activePanel = PanelSearch
			} else if m.activePanel == PanelSearch {
				m.activePanel = PanelQueue
			} else {
				m.activePanel = PanelSearch
				m.searchFocused = true
				m.searchInput.Focus()
			}
		}
		return m, nil

	case "esc":
		if m.activePage == PagePlaylists && m.plOpen != nil {
			m.closePlaylist()
			return m, nil
		}
		if m.activePage == PageStream && (m.isLoadingArtist || m.isLoadingAlbum) {
			cmd := m.cancelBrowseLoad()
			m.setStatus("Cancelled")
			return m, cmd
		}
		if m.activePage == PageStream && m.openArtist != nil && m.openAlbum == nil && !m.isLoadingAlbum {
			m.leaveArtistView()
			m.albumTracks = nil
			m.albums = nil
			m.albumMode = false
			m.searchInput.SetValue("")
			m.restoreBrowseRestore()
			m.setStatus("Back to results")
			return m, m.refreshCoverCmd()
		}
		if m.activePage == PageStream && (m.openAlbum != nil || m.isLoadingAlbum || m.albumCoverURL != "") {
			coverCmd := m.leaveAlbumView()
			if m.openArtist != nil {
				m.artistShowsAlbums = true
				m.albumMode = true
				m.resetStreamCursor()
				m.setStatus(fmt.Sprintf("%s — %d releases", m.openArtist.Name, len(m.openArtist.Albums)))
				if m.artistArtURL != "" {
					m.albumSeq++
					m.albumArtURL = ""
					return m, tea.Batch(coverCmd, loadAlbumArtCmd(m.artistArtURL, m.albumSeq))
				}
				return m, coverCmd
			}
			m.restoreBrowseRestore()
			m.setStatus("Albums")
			return m, coverCmd
		}
		if m.activePage == PageSettings && m.settingsEditField {
			m.settingsEditField = false
			m.settingsEditInput.Blur()
			return m, nil
		}
		return m, nil

	case "backspace":
		if m.activePage == PageSettings && !m.settingsEditField &&
			m.settingsCursor >= 0 && m.settingsCursor < len(settingDefs) {
			if rm := settingDefs[m.settingsCursor].remove; rm != nil {
				return m, rm(&m)
			}
		}
		return m, nil

	case "up", "k":
		if m.activePage == PageSettings && !m.settingsEditField {
			if m.settingsCursor > 0 {
				m.settingsCursor--
				m.clampSettingsOffset()
			}
			return m, nil
		}
		switch m.activePanel {
		case PanelSearch:
			switch m.activePage {
			case PageHistory:
				if m.historyCursor > 0 {
					m.historyCursor--
					m.clampHistoryOffset()
				}
			case PageFavorites:
				if m.favTab != favSongs {
					m.moveSavedCursor(-1)
				} else if m.favCursor > 0 {
					m.favCursor--
					m.clampFavoritesOffset()
				}
			case PagePlaylists:
				m.movePlCursor(-1)
			case PageLibrary:
				if m.libraryCursor > 0 {
					m.libraryCursor--
					m.clampLibraryOffset()
				}
			default:
				if m.searchCursor > 0 {
					m.searchCursor--
					m.clampSearchOffset()
				}
			}
		case PanelQueue:
			if m.queueCursor > 0 {
				m.queueCursor--
				m.clampQueueOffset()
			}
		}
		return m, nil

	case "down", "j":
		if m.activePage == PageSettings && !m.settingsEditField {
			if m.settingsCursor < len(settingDefs)-1 {
				m.settingsCursor++
				m.clampSettingsOffset()
			}
			return m, nil
		}
		switch m.activePanel {
		case PanelSearch:
			switch m.activePage {
			case PageHistory:
				maxIdx := len(m.history) - 1
				if m.historyCursor < maxIdx {
					m.historyCursor++
					m.clampHistoryOffset()
				}
			case PageFavorites:
				maxIdx := len(m.favorites) - 1
				if m.favTab != favSongs {
					m.moveSavedCursor(1)
				} else if m.favCursor < maxIdx {
					m.favCursor++
					m.clampFavoritesOffset()
				}
			case PagePlaylists:
				m.movePlCursor(1)
			case PageLibrary:
				maxIdx := len(m.filteredLibrary()) - 1
				if m.libraryCursor < maxIdx {
					m.libraryCursor++
					m.clampLibraryOffset()
				}
			default:
				if m.searchCursor < m.streamListLen()-1 {
					m.searchCursor++
					m.clampSearchOffset()
				}
			}
		case PanelQueue:
			if m.queueCursor < m.queue.Len()-1 {
				m.queueCursor++
				m.clampQueueOffset()
			}
		}
		return m, nil

	case "enter":
		if m.activePage == PageSettings {
			return m.activateSettingsItem()
		}

		return m, m.activateSelection()

	case " ":
		return m, m.togglePlayPause()

	case "n", "right":
		return m, m.nextTrack()

	case "p", "left":
		return m, m.prevTrack()

	case "A":
		if m.browsingHere() && m.openArtist != nil && m.openAlbum == nil {
			m.artistShowsAlbums = !m.artistShowsAlbums
			m.albumMode = m.artistShowsAlbums
			m.resetStreamCursor()
			if m.artistShowsAlbums {
				m.setStatus(fmt.Sprintf("%s — %d releases", m.openArtist.Name, len(m.openArtist.Albums)))
			} else {
				m.setStatus(fmt.Sprintf("%s — %d songs", m.openArtist.Name, len(m.artistSongs)))
			}
			return m, nil
		}
		return m, m.openArtistOfSelected()
	case "a":
		if m.browsingHere() && m.openAlbum != nil && len(m.albumTracks) > 0 {
			cmd := m.queueAll(m.albumTracks)
			m.setStatus(fmt.Sprintf("Queued %d tracks from %s", len(m.albumTracks), m.openAlbum.Title))
			return m, cmd
		}
		return m, m.openAlbumOfSelected()

	case "e":
		if m.activePage == PagePlaylists && m.plOpen != nil && m.activePanel == PanelSearch {
			if len(m.plOpen.Tracks) == 0 {
				return m, nil
			}
			m.setStatus(fmt.Sprintf("Queued %d tracks", len(m.plOpen.Tracks)))
			return m, m.queueTracks(m.plOpen.Tracks)
		}
		if !m.browsingHere() {
			return m, nil
		}
		list := m.results
		if m.streamShowsTracks() {
			list = m.streamTracks()
		} else if m.albumMode {
			m.setStatus("Open an album to queue its tracks")
			return m, nil
		}
		if len(list) == 0 {
			m.setStatus("Nothing to queue")
			return m, nil
		}
		cmd := m.queueAll(list)
		m.setStatus(fmt.Sprintf("Queued %d tracks", len(list)))
		return m, cmd

	case "X":
		if m.activePage == PagePlaylists && m.plOpen != nil && m.activePanel == PanelSearch {
			if len(m.plOpen.Tracks) == 0 {
				return m, nil
			}
			return m, m.downloadAll(m.plOpen.Tracks)
		}
		if !m.browsingHere() {
			return m, nil
		}
		list := m.results
		if m.streamShowsTracks() {
			list = m.streamTracks()
		} else if m.albumMode {
			m.setStatus("Open an album to download its tracks")
			return m, nil
		}
		if len(list) == 0 {
			m.setStatus("Nothing to download")
			return m, nil
		}
		ts := make([]queue.Track, len(list))
		for i, r := range list {
			ts[i] = m.resolveTrack(r)
		}
		return m, m.downloadAll(ts)

	case "v":
		if m.activePage == PageSettings {
			m.setStatus("The visualizer is not shown on the settings page")
			return m, nil
		}
		if !m.npOn && !m.npFits() {
			m.setStatus("Terminal too short for the visualizer — make the window taller")
			return m, nil
		}
		m.npOn = !m.npOn
		m.settings.VisualizerOn = m.npOn
		save := saveSettingsCmd(m.db, m.settings)
		if m.npOn {
			m.setStatus("Visualizer on  ([v] hide)")
			m.clampSearchOffset()
			return m, tea.Batch(save, m.refreshCoverCmd())
		}
		m.setStatus("Visualizer off")
		return m, tea.Batch(save, m.resumePlayerTick())

	case "y":
		if m.activePage == PageSettings {
			m.setStatus("The lyrics pane is not shown on the settings page")
			return m, nil
		}
		if !m.lyricsOn && !m.lyricsFits() {
			m.setStatus("Terminal too short for the lyrics pane — make the window taller")
			return m, nil
		}
		m.lyricsOn = !m.lyricsOn
		m.settings.LyricsOn = m.lyricsOn
		save := saveSettingsCmd(m.db, m.settings)
		m.clampQueueOffset()
		if !m.lyricsOn {
			m.setStatus("Lyrics off")
			return m, save
		}
		m.setStatus("Lyrics on  ([y] hide)")
		if t, ok := m.queue.Current(); ok {
			if cmd := m.loadLyricsCmd(t); cmd != nil {
				return m, tea.Batch(save, cmd)
			}
		}
		return m, save

	case "z":
		m.settings.ShowHints = !m.settings.ShowHints
		if m.settings.ShowHints {
			m.setStatus("Key hints shown")
		} else {
			m.setStatus("Key hints hidden  (z to bring them back)")
		}
		return m, saveSettingsCmd(m.db, m.settings)

	case "g":
		m.moveCursorToEdge(false)
		return m, nil

	case "G":
		m.moveCursorToEdge(true)
		return m, nil

	case "l", "ctrl+f":
		m.position = min(m.position+5, m.duration)
		if m.player != nil {
			m.player.Seek(5)
		}
		m.updatePresence()
		return m, nil

	case "L":
		if m.activePage != PageLibrary {
			m.switchPage(PageLibrary)
			msg := fmt.Sprintf("Library: %d tracks  (type to filter)", len(m.library))
			if len(m.library) == 0 {
				msg = "No downloaded tracks"
			}
			m.setStatus(msg)
		}
		return m, nil

	case "f":
		switch {
		case m.activePage == PageFavorites && m.activePanel == PanelSearch:
			if m.favTab == favSongs && len(m.favorites) > 0 && m.favCursor >= 0 && m.favCursor < len(m.favorites) {
				return m, m.toggleFavorite(m.favorites[m.favCursor])
			}
		case m.activePage == PageLibrary && m.activePanel == PanelSearch:
			tracks := m.filteredLibrary()
			if m.libraryCursor >= 0 && m.libraryCursor < len(tracks) {
				return m, m.toggleFavorite(tracks[m.libraryCursor])
			}
		case m.activePanel == PanelQueue && m.selectedQueueIndex() >= 0:
			t := m.queue.Tracks()[m.selectedQueueIndex()]
			return m, m.toggleFavorite(t)
		default:
			if m.activePage != PageSettings && m.activePanel == PanelSearch {
				list := m.results
				if m.streamShowsTracks() {
					list = m.streamTracks()
				}
				if len(list) > 0 && m.searchCursor >= 0 && m.searchCursor < len(list) {
					r := list[m.searchCursor]
					t := m.resolveTrack(r)
					return m, m.toggleFavorite(t)
				}
			}
		}
		return m, nil

	case "h", "ctrl+b":
		m.position = max(m.position-5, 0)
		if m.player != nil {
			m.player.Seek(-5)
		}
		return m, nil

	case "+", "=":
		if m.activePage == PageSettings && !m.settingsEditField {
			return m, m.adjustSetting(+1)
		}
		return m, m.changeVolume(+5)

	case "-", "_":
		if m.activePage == PageSettings && !m.settingsEditField {
			return m, m.adjustSetting(-1)
		}
		return m, m.changeVolume(-5)

	case "x":
		switch {
		case m.activePage == PageStream && m.activePanel == PanelSearch:
			if m.openAlbum == nil && m.albumMode {
				albums := m.streamAlbums()
				if len(albums) == 0 || m.searchCursor < 0 || m.searchCursor >= len(albums) {
					return m, nil
				}
				a := albums[m.searchCursor]
				m.setStatus("Fetching " + a.Title + "…")
				return m, downloadAlbumCmd(a, m.downloadDir())
			}
			list := m.results
			if m.streamShowsTracks() {
				list = m.streamTracks()
			}
			if len(list) == 0 || m.searchCursor < 0 || m.searchCursor >= len(list) {
				return m, nil
			}
			r := list[m.searchCursor]
			t := m.resolveTrack(r)
			m.ensureDownloader()
			if m.downloader.HasPendingJob(t.ID) {
				m.setStatus("Already in download queue: " + t.Title)
				return m, nil
			}
			if m.downloader.IsDownloaded(t.ID, t.Title, r.Uploader, m.downloadDir()) {
				m.setStatus("Already downloaded: " + t.Title)
				return m, nil
			}
			if t.URL == "" {
				m.pendingResolve = &pendingDownloadResolve{
					TrackID:  t.ID,
					Title:    t.Title,
					Uploader: r.Uploader,
					CoverURL: r.CoverURL,
					Action:   "download",
				}
				m.setStatus("Fetching URL…")
				return m, resolveURLCmd(t.Artist, t.Title, m.pendingResolve)
			}
			m.downloader.Enqueue(t.ID, t.Title, r.Uploader, t.URL, m.downloadDir(), r.CoverURL)
			m.switchPage(PageDownloads)
			m.setStatus("Download queued: " + t.Title)
			return m, downloadCmd(m.downloader)

		case m.activePage != PageSettings && m.activePanel == PanelQueue && m.queue.Len() > 0:
			if m.selectedQueueIndex() < 0 {
				return m, nil
			}
			t := m.queue.Tracks()[m.selectedQueueIndex()]
			m.ensureDownloader()
			if m.downloader.HasPendingJob(t.ID) {
				m.setStatus("Already in download queue: " + t.Title)
				return m, nil
			}
			if m.downloader.IsDownloaded(t.ID, t.Title, t.Artist, m.downloadDir()) {
				m.setStatus("Already downloaded: " + t.Title)
				return m, nil
			}
			if t.URL == "" {
				m.pendingResolve = &pendingDownloadResolve{
					TrackID:  t.ID,
					Title:    t.Title,
					Uploader: t.Artist,
					CoverURL: t.CoverURL,
					Action:   "download",
				}
				m.setStatus("Fetching URL…")
				return m, resolveURLCmd(t.Artist, t.Title, m.pendingResolve)
			}
			m.downloader.Enqueue(t.ID, t.Title, t.Artist, t.URL, m.downloadDir(), t.CoverURL)
			m.switchPage(PageDownloads)
			m.setStatus("Download queued: " + t.Title)
			return m, downloadCmd(m.downloader)

		case m.activePage == PageFavorites && m.activePanel == PanelSearch:
			if m.favTab != favSongs || len(m.favorites) == 0 || m.favCursor < 0 || m.favCursor >= len(m.favorites) {
				return m, nil
			}
			t := m.favorites[m.favCursor]
			m.ensureDownloader()
			if m.downloader.HasPendingJob(t.ID) {
				m.setStatus("Already in download queue: " + t.Title)
				return m, nil
			}
			if m.downloader.IsDownloaded(t.ID, t.Title, t.Artist, m.downloadDir()) {
				m.setStatus("Already downloaded: " + t.Title)
				return m, nil
			}
			if t.URL == "" {
				m.pendingResolve = &pendingDownloadResolve{
					TrackID:  t.ID,
					Title:    t.Title,
					Uploader: t.Artist,
					CoverURL: t.CoverURL,
					Action:   "download",
				}
				m.setStatus("Fetching URL…")
				return m, resolveURLCmd(t.Artist, t.Title, m.pendingResolve)
			}
			m.downloader.Enqueue(t.ID, t.Title, t.Artist, t.URL, m.downloadDir(), t.CoverURL)
			m.switchPage(PageDownloads)
			m.setStatus("Download queued: " + t.Title)
			return m, downloadCmd(m.downloader)

		case m.activePage == PageHistory && m.activePanel == PanelSearch:
			if len(m.history) == 0 || m.historyCursor < 0 || m.historyCursor >= len(m.history) {
				return m, nil
			}
			e := m.history[m.historyCursor]
			m.ensureDownloader()
			if m.downloader.HasPendingJob(e.TrackID) {
				m.setStatus("Already in download queue: " + e.Title)
				return m, nil
			}
			if m.downloader.IsDownloaded(e.TrackID, e.Title, e.Artist, m.downloadDir()) {
				m.setStatus("Already downloaded: " + e.Title)
				return m, nil
			}
			if t := historyEntryTrack(e); t.URL != "" {
				m.downloader.Enqueue(t.ID, t.Title, t.Artist, t.URL, m.downloadDir(), t.CoverURL)
				m.switchPage(PageDownloads)
				m.setStatus("Download queued: " + t.Title)
				return m, downloadCmd(m.downloader)
			}
			m.pendingResolve = &pendingDownloadResolve{
				TrackID:  e.TrackID,
				Title:    e.Title,
				Uploader: e.Artist,
				CoverURL: e.CoverURL,
				Action:   "download",
			}
			m.setStatus("Fetching URL…")
			return m, resolveURLCmd(e.Artist, e.Title, m.pendingResolve)
		}
		return m, nil

	case "d", "delete":
		if m.activePanel == PanelQueue && m.queue.Len() > 0 {
			idx := m.selectedQueueIndex()
			removed := m.queue.Remove(idx)
			if removed && m.queue.Len() == 0 {
				m.queueCursor = 0
				m.playerState = player.StateStopped
				m.position = 0
				m.duration = 0
				m.updatePresence()
			} else {
				if m.queueCursor >= m.queue.Len() {
					m.queueCursor = max(0, m.queue.Len()-1)
				}
			}
			if m.queue.CurrentIndex() < 0 {
				m.playerState = player.StateStopped
				if m.player != nil {
					m.player.Stop()
				}
				m.updatePresence()
			}
			return m, saveQueueCmd(m.db, m.queue)
		}
		if m.activePage == PagePlaylists && m.activePanel == PanelSearch && !m.searchFocused {
			if m.plOpen != nil {
				m.removeFromPlaylist()
			} else {
				m.askDeletePlaylist()
			}
			return m, nil
		}
		if m.activePage == PageLibrary && m.activePanel == PanelSearch && !m.searchFocused {
			tracks := m.filteredLibrary()
			if m.libraryCursor >= 0 && m.libraryCursor < len(tracks) {
				t := tracks[m.libraryCursor]
				action := lipgloss.NewStyle().Foreground(colorText).Bold(true).Render("Delete")
				title := lipgloss.NewStyle().Foreground(colorText).Render("\"" + t.Title + "\"?")
				m.startConfirm(confirmDeleteTrack, t.Title)
				m.setStatus(confirmStatus(action, title))
				return m, nil
			}
			return m, nil
		}

	case "D":
		if m.queue.Len() == 0 {
			return m, nil
		}
		if !m.isConfirming() {
			action := lipgloss.NewStyle().Foreground(colorText).Bold(true).Render("Clear queue?")
			m.startConfirm(confirmClearQueue, "")
			m.setStatus(confirmStatus(action, ""))
			return m, nil
		}
		return m, nil

	case "U":
		if m.updateAvailable != "" && m.updateAvailable != "latest" {
			action := lipgloss.NewStyle().Foreground(colorText).Bold(true).Render("Update to")
			verStr := lipgloss.NewStyle().Foreground(colorAccent2).Bold(true).Render(m.updateAvailable + "?")
			m.startConfirm(confirmUpdate, m.updateAvailable)
			m.setStatus(confirmStatus(action, verStr))
			return m, nil
		}
		m.updateCheckManual = true
		m.setStatus("Checking for updates…")
		return m, checkUpdateCmd(ver.Version)

	case "C":
		if m.activePage != PageHistory || len(m.history) == 0 {
			return m, nil
		}
		if !m.isConfirming() {
			action := lipgloss.NewStyle().Foreground(colorText).Bold(true).Render("Clear history?")
			m.startConfirm(confirmClearHistory, "")
			m.setStatus(confirmStatus(action, ""))
			return m, nil
		}
		return m, nil

	case "u":
		return m, m.copyLinkAction()

	case "m":
		return m, m.addToPlaylistAction()

	case "M":
		return m, m.savePlaylistAction()

	case "c":
		return m, m.toggleAutoplayAction()

	case "s":
		return m, m.toggleShuffleAction()

	case "r":
		return m, m.cycleRepeatAction()

	case "b":
		return m, m.toggleSavedAction()

	case "ctrl+up", "ctrl+down":
		if m.activePage == PagePlaylists && m.plOpen != nil && m.activePanel == PanelSearch {
			step := 1
			if msg.String() == "ctrl+up" {
				step = -1
			}
			m.movePlaylistSong(step)
			return m, nil
		}
		idx := m.selectedQueueIndex()
		cur := m.queue.CurrentIndex()
		if m.activePage != PageStream || m.activePanel != PanelQueue || idx < 0 || m.queue.IsShuffle() || idx <= cur {
			return m, nil
		}
		to := idx + 1
		if msg.String() == "ctrl+up" {
			to = idx - 1
		}
		if to <= cur || to >= m.queue.Len() {
			return m, nil
		}
		if to < idx {
			m.queue.MoveUp(idx)
		} else {
			m.queue.MoveDown(idx)
		}
		m.queueCursor = m.queuePlaceOf(to)
		m.clampQueueOffset()
		return m, saveQueueCmd(m.db, m.queue)
	}

	return m, nil
}

func (m *Model) handleGlobalKey(msg tea.KeyMsg) (handled bool, cmd tea.Cmd) {
	for _, b := range Keys.Globals() {
		if !key.Matches(msg, b) {
			continue
		}
		switch msg.String() {
		case "1":
			if m.activePage != PageStream {
				m.switchPage(PageStream)
				m.setStatus("")
			}
			return true, nil
		case "2":
			if m.activePage != PageFavorites {
				m.switchPage(PageFavorites)
				count := len(m.favorites)
				statusMsg := fmt.Sprintf("Favorites: %d tracks  (f to toggle, 2 for artists and albums)", count)
				if count == 0 {
					statusMsg = "No favorites yet — press f on any track"
				}
				m.setStatus(statusMsg)
			} else {
				m.switchFavTab(1)
			}
			return true, nil
		case "3":
			if m.activePage != PageLibrary {
				m.switchPage(PageLibrary)
				statusMsg := fmt.Sprintf("Library: %d tracks  (type to filter)", len(m.library))
				if len(m.library) == 0 {
					statusMsg = "No downloaded tracks"
				}
				m.setStatus(statusMsg)
			}
			return true, nil
		case "4":
			if m.activePage != PageHistory {
				m.switchPage(PageHistory)
				m.setStatus("")
			}
			m.loadPlayHistory()
			return true, nil
		case "5":
			if m.activePage != PageDownloads {
				m.switchPage(PageDownloads)
				n := 0
				if m.downloader != nil {
					n = len(m.downloader.Jobs())
				}
				if n == 0 {
					m.setStatus("No downloads yet — press x on any track")
				} else {
					m.setStatus(fmt.Sprintf("Downloads: %d", n))
				}
			}
			return true, nil
		case "6":
			if m.activePage != PagePlaylists {
				m.switchPage(PagePlaylists)
				m.setStatus("")
			}
			return true, nil
		case "7":
			if m.activePage != PageSettings {
				m.switchPage(PageSettings)
				m.setStatus("")
			}
			return true, nil
		case "R":
			if m.activePage != PageStream {
				m.switchPage(PageStream)
			}
			m.recsSeq++
			m.showingRecommendations = true
			m.results = nil
			m.searchCursor = 0
			m.searchOffset = 0
			m.setStatus("Loading recommendations…")
			return true, fetchRecommendationsCmd(m.recsSeq, m.settings.SearchLimit, m.db)
		case "o":
			path := m.downloadDir()
			if err := openInOS(path); err != nil {
				m.setStatus("Failed to open: " + err.Error())
			} else {
				m.setStatus("Opened: " + path)
			}
			return true, nil
		}
		return true, nil
	}
	return false, nil
}

func (m *Model) loadPlayHistory() {
	if m.db == nil {
		m.historyLoaded = true
		return
	}
	entries, loadErr := m.db.LoadPlayHistory(100, 0)
	if loadErr != nil {
		m.err = loadErr
	} else {
		m.history = entries
	}
	m.historyLoaded = true
}

func (m *Model) toggleFavorite(t queue.Track) tea.Cmd {
	if m.favoriteSet[t.ID] {
		delete(m.favoriteSet, t.ID)
		for i, ft := range m.favorites {
			if ft.ID == t.ID {
				m.favorites = append(m.favorites[:i], m.favorites[i+1:]...)
				break
			}
		}
		m.setStatus("Removed from favorites: " + t.Title)
	} else {
		m.favoriteSet[t.ID] = true
		m.favorites = append([]queue.Track{t}, m.favorites...)
		m.setStatus("Added to favorites: " + t.Title)
	}
	return saveFavoritesCmd(m.db, m.favorites)
}
