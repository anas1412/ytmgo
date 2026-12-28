package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	"ytmgo/internal/clipboard"
	"ytmgo/internal/downloader"
	"ytmgo/internal/lastfm"
	"ytmgo/internal/lyrics"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	ver "ytmgo/internal/version"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleSearchResults(msg SearchResultsMsg) (tea.Model, tea.Cmd) {
	m.isSearching = false
	if m.showingRecommendations {
		return m, nil
	}
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Search failed: " + msg.Error.Error())
	} else {
		m.results = msg.Results
		m.resultsTitle = msg.Title
		m.searchCursor = 0
		m.searchOffset = 0
		switch {
		case msg.Notice != "":
			m.setStatus(msg.Notice)
		case len(msg.Results) > 0:
			m.setStatus(fmt.Sprintf("Found %d results", len(msg.Results)))
		default:
			m.setStatus("No results found")
		}
	}
	return m, nil
}

func (m Model) handleRecommendations(msg RecommendationsMsg) (tea.Model, tea.Cmd) {
	if msg.Seq != m.recsSeq {
		return m, nil
	}
	m.showingRecommendations = msg.Error == nil
	m.recsLoaded = true
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Recommendations unavailable: " + msg.Error.Error())
	} else {
		m.results = msg.Results
		m.recommendations = msg.Results
		m.searchCursor = 0
		m.searchOffset = 0
		if len(msg.Results) > 0 {
			m.setStatus(fmt.Sprintf("%d recommendations", len(msg.Results)))
		} else {
			m.setStatus("No recommendations available")
		}
	}
	return m, nil
}

func (m Model) handleAlbumTracks(msg AlbumTracksMsg) (tea.Model, tea.Cmd) {
	m.isLoadingAlbum = false
	if msg.Seq != m.albumSeq {
		return m, nil
	}
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Cannot open album: " + msg.Error.Error())
		return m, nil
	}
	alb := msg.Album
	m.openAlbum = &alb
	m.albumTracks = msg.Tracks
	artURL := alb.CoverURL
	if artURL == "" && len(msg.Tracks) > 0 {
		artURL = msg.Tracks[0].CoverURL
	}
	var cmds []tea.Cmd
	if artURL != "" && artURL != m.albumArtURL {
		if cmd := loadAlbumArtCmd(artURL, m.albumSeq); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if m.openArtist == nil && alb.ArtistBrowseID != "" {
		cmds = append(cmds, artistBehindAlbumCmd(alb.ArtistBrowseID, alb.BrowseID))
	}
	m.resetStreamCursor()
	m.setStatus(fmt.Sprintf("%s — %d tracks  ([a] queue all songs · [esc] back)", alb.Title, len(msg.Tracks)))
	if alb.CoverURL != "" {
		m.albumCoverURL = alb.CoverURL
	}
	return m, tea.Batch(cmds...)
}

func (m Model) handleAlbumDownload(msg AlbumDownloadMsg) (tea.Model, tea.Cmd) {
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Album download failed: " + msg.Error.Error())
		return m, nil
	}
	alb := msg.Album
	m.ensureDownloader()
	for i, t := range alb.Tracks {
		stem := downloader.AlbumStem(i+1, len(alb.Tracks), t.Title)
		m.downloader.EnqueueAs(t.VideoID, t.Title, alb.Artist,
			ytmusic.WatchURL(t.VideoID), msg.Dir, t.CoverURL, stem)
	}
	m.switchPage(PageDownloads)
	m.setStatus(fmt.Sprintf("Downloading %s — %d tracks", alb.Title, len(alb.Tracks)))
	return m, downloadCmd(m.downloader)
}

func (m Model) handleLyricsLoaded(msg LyricsLoadedMsg) (tea.Model, tea.Cmd) {
	m.lyricsLoading = false
	if msg.Seq != m.lyricsSeq || msg.TrackID != m.lyricsTrackID {
		return m, nil
	}
	switch {
	case msg.Error != nil && !errors.Is(msg.Error, lyrics.ErrNotFound):
		m.lyricLines = nil
		m.lyricsErr = "Lyrics unavailable: " + msg.Error.Error()
	case msg.Lyrics == nil || len(msg.Lyrics.Lines) == 0:
		m.lyricLines = nil
		m.lyricsErr = "No lyrics found"
	default:
		m.lyricsErr = ""
		m.lyricLines = msg.Lyrics.Lines
		m.lyricsSynced = msg.Lyrics.Synced
		m.lyricsOffset = 0
		m.lyricsFollow = true
	}
	return m, nil
}

func (m Model) handleUpdateCheck(msg UpdateCheckMsg) (tea.Model, tea.Cmd) {
	if msg.LatestVersion == "" {
		if m.updateCheckManual {
			m.updateCheckManual = false
			m.setStatus("Update check failed")
		}
		return m, nil
	}
	if msg.LatestVersion != ver.Version {
		if ver.Version == "dev" {
			return m, nil
		}
		m.updateAvailable = msg.LatestVersion
	} else {
		m.updateAvailable = "latest"
	}

	if m.updateCheckManual {
		m.updateCheckManual = false
		if m.updateAvailable == "latest" {
			m.setStatus("Already up to date (" + ver.Version + ")")
		} else {
			m.setStatus("Update " + m.updateAvailable + " available — press U")
		}
	}
	return m, nil
}

func (m Model) handleUpdateResult(msg UpdateResultMsg) (tea.Model, tea.Cmd) {
	if msg.Error != nil {
		m.setStatus("✗ " + msg.Error.Error())
		return m, nil
	}
	m.setStatus("Update complete, restarting…")
	exe, err := os.Executable()
	if err != nil {
		m.setStatus("✗ Cannot restart: " + err.Error())
		return m, nil
	}
	exec.Command(exe).Start()
	return m, tea.Quit
}

func (m Model) handleQuote(msg QuoteMsg) (tea.Model, tea.Cmd) {
	if msg.Seq != m.quoteSeq {
		return m, nil
	}
	m.currentQuote = fmt.Sprintf(`"%s" — %s`, msg.Quote, msg.Author)
	return m, nil
}

func (m Model) handleLibraryScan(msg LibraryScanMsg) (tea.Model, tea.Cmd) {
	m.library = msg.Tracks
	m.libraryLoaded = true
	m.backfillQueueFromLibrary()
	if len(msg.Tracks) > 0 {
		m.setStatus(fmt.Sprintf("Library: %d tracks", len(msg.Tracks)))
	}
	return m, nil
}

const maxFailedInARow = 3

func (m Model) handleSettingsSaved(msg SettingsSavedMsg) (tea.Model, tea.Cmd) {
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Failed to save settings: " + msg.Error.Error())
	} else if m.activePage == PageSettings {
		m.setStatus("Settings saved")
	}
	return m, nil
}

func (m Model) handleDownloadProgress(msg DownloadProgressMsg) (tea.Model, tea.Cmd) {
	if msg.Done {
		if msg.Status == downloader.StatusSkipped {
			m.setStatus("Already downloaded: " + msg.Title)
		}
		m.queue.UpdateTrack(msg.TrackID, func(t *queue.Track) {
			t.Downloaded = true
			if msg.FilePath != "" {
				t.FilePath = msg.FilePath
			}
		})
		if msg.FilePath != "" && msg.Title != "" {
			alreadyInLibrary := false
			for _, lt := range m.library {
				if lt.FilePath == msg.FilePath {
					alreadyInLibrary = true
					break
				}
			}
			if !alreadyInLibrary {
				m.library = append(m.library, queue.Track{
					ID:         msg.TrackID,
					Title:      msg.Title,
					Artist:     msg.Uploader,
					FilePath:   msg.FilePath,
					Downloaded: true,
				})
			}
		}
		if m.playerState == player.StateStopped {
			tracks := m.queue.Tracks()
			for i, t := range tracks {
				if t.ID == msg.TrackID && t.Downloaded && t.FilePath != "" {
					m.queue.SetCurrentIndex(i)
					m.queueCursor = m.queuePlaceOf(i)
					playCmd := m.resolveAndPlayCmd(t)
					if playCmd == nil {
						return m, tea.Batch(downloadCmd(m.downloader), saveQueueCmd(m.db, m.queue))
					}
					return m, tea.Batch(downloadCmd(m.downloader), playCmd, saveQueueCmd(m.db, m.queue))
				}
			}
		}
	}
	return m, downloadCmd(m.downloader)
}

func (m Model) handleURLResolved(msg URLResolvedMsg) (tea.Model, tea.Cmd) {
	if m.pendingResolve == nil || m.pendingResolve.TrackID != msg.TrackID || m.pendingResolve.Action != msg.Action {
		return m, nil
	}
	m.pendingResolve = nil

	if msg.Error != nil {
		switch msg.Action {
		case "play":
			m.err = fmt.Errorf("failed to resolve stream URL: %w", msg.Error)
			m.playerState = player.StateStopped
			m.setStatus("Cannot play '" + msg.Title + "': " + msg.Error.Error())
		case "download":
			m.setStatus("No URL available for: " + msg.Title)
		}
		return m, nil
	}

	if msg.URL != "" && msg.TrackID != "" {
		m.resolvedURLs[msg.TrackID] = msg.URL
		if m.db != nil {
			_ = m.db.SaveCachedURL(msg.TrackID, msg.URL)
		}
	}

	switch msg.Action {
	case "download":
		m.ensureDownloader()
		m.downloader.Enqueue(msg.TrackID, msg.Title, msg.Uploader, msg.URL, m.downloadDir(), msg.CoverURL)
		m.switchPage(PageDownloads)
		m.setStatus("Download queued: " + msg.Title)
		return m, downloadCmd(m.downloader)

	case "play":
		t := msg.Track
		if playCmd := m.startTrackPlayback(msg.URL, t); playCmd != nil {
			return m, playCmd
		}
		return m, nil
	}

	return m, nil
}

func (m Model) handleURLPrefetched(msg URLPrefetchedMsg) (tea.Model, tea.Cmd) {
	if msg.URL == "" || msg.TrackID == "" {
		return m, nil
	}
	m.resolvedURLs[msg.TrackID] = msg.URL
	if m.db != nil {
		_ = m.db.SaveCachedURL(msg.TrackID, msg.URL)
	}
	return m, nil
}

func (m Model) handlePosition(msg PositionMsg) (tea.Model, tea.Cmd) {
	m.position = msg.Position
	if msg.Duration > 0 {
		m.duration = msg.Duration
	}
	m.lastPosition = msg.Position
	m.lastPositionAt = time.Now()

	m.updateMPRIS()

	var autoplayCmd tea.Cmd
	if m.settings.AutoplayEnabled &&
		!m.autoplayFired &&
		m.playerState == player.StatePlaying &&
		m.duration > 0 &&
		m.duration-m.position <= 30 &&
		m.queue.IsLastTrack() {
		m.autoplayFired = true
		m.setStatus("Autoplay fetching suggestions…")
		autoplayCmd = fetchAutoplayCmd(m.db)
	}

	var scrobbleCmd tea.Cmd
	if m.settings.LastFMSessionKey != "" && !m.scrobbled &&
		m.playerState == player.StatePlaying &&
		lastfm.ShouldScrobble(m.position, m.duration) {
		if t, ok := m.queue.Current(); ok {
			m.scrobbled = true
			scrobbleCmd = lastfmScrobbleCmd(m.settings.LastFMSessionKey, t, m.scrobbleStart)
		}
	}

	if m.player != nil {
		cmds := []tea.Cmd{positionCmd(m.player)}
		if autoplayCmd != nil {
			cmds = append(cmds, autoplayCmd)
		}
		if scrobbleCmd != nil {
			cmds = append(cmds, scrobbleCmd)
		}
		return m, tea.Batch(cmds...)
	}
	return m, scrobbleCmd
}

func (m Model) handleLastFMToken(msg LastFMTokenMsg) (tea.Model, tea.Cmd) {
	if msg.Error != nil {
		m.setStatus("Last.fm: " + msg.Error.Error())
		return m, nil
	}
	m.lastfmToken = msg.Token
	m.lastfmTokenAt = time.Now()
	link := lastfm.AuthURL(msg.Token)
	opened := openInOS(link) == nil
	copied := clipboard.Copy(link) == nil
	switch {
	case opened && copied:
		m.setStatus("Last.fm: opened in your browser (link also copied) — click Allow and ytmgo will connect on its own")
	case opened:
		m.setStatus("Last.fm: opened in your browser — click Allow and ytmgo will connect on its own")
	case copied:
		m.setStatus("Last.fm: link copied — open it and click Allow; ytmgo will connect on its own")
	default:
		m.setStatus("Last.fm: open the link shown under the row and click Allow; ytmgo will connect on its own")
	}
	return m, lastfmPollCmd(msg.Token)
}

func (m Model) handleLastFMPoll(msg LastFMPollMsg) (tea.Model, tea.Cmd) {
	if msg.Token == "" || msg.Token != m.lastfmToken {
		return m, nil
	}
	return m, lastfmSessionCmd(msg.Token, true)
}

func (m Model) handleLastFMSession(msg LastFMSessionMsg) (tea.Model, tea.Cmd) {
	if errors.Is(msg.Error, lastfm.ErrNotAuthorized) {
		if !msg.Polled {
			m.setStatus("Last.fm: not approved yet — click Allow on the Last.fm page; ytmgo is watching for it")
			return m, nil
		}
		if m.lastfmToken == "" {
			return m, nil
		}
		if time.Since(m.lastfmTokenAt) > lastfmPollTimeout {
			m.lastfmToken = ""
			m.setStatus("Last.fm: no approval after 10 minutes — press Enter for a fresh link")
			return m, nil
		}
		return m, lastfmPollCmd(m.lastfmToken)
	}
	if msg.Error != nil {
		m.lastfmToken = ""
		m.setStatus("Last.fm: " + msg.Error.Error())
		return m, nil
	}
	m.lastfmToken = ""
	m.settings.LastFMSessionKey = msg.Session.Key
	m.settings.LastFMUser = msg.Session.User
	m.setStatus("Last.fm: connected as " + msg.Session.User + " — scrobbling on")
	return m, saveSettingsCmd(m.db, m.settings)
}

func (m Model) handleLastFMErr(msg LastFMErrMsg) (tea.Model, tea.Cmd) {
	m.setStatus("Last.fm " + msg.Op + " failed: " + msg.Error.Error())
	return m, nil
}

func (m Model) handleSongEnded(msg SongEndedMsg) (tea.Model, tea.Cmd) {
	m.endedListening = false

	if msg.Natural {
		m.failedInARow = 0
	} else {
		m.failedInARow++
		if m.failedInARow >= maxFailedInARow {
			m.failedInARow = 0
			m.playerState = player.StateStopped
			if m.player != nil {
				m.player.Stop()
			}
			m.position, m.duration = 0, 0
			m.updatePresence()
			m.setStatus("Nothing will play — mpv could not open " +
				strconv.Itoa(maxFailedInARow) + " tracks in a row. Update yt-dlp: yt-dlp -U")
			return m, nil
		}
	}

	for {
		t, ok := m.queue.Next()
		if !ok {
			if m.settings.AutoplayEnabled && !m.autoplayFired {
				m.autoplayFired = true
				m.playerState = player.StateStopped
				m.player.Stop()
				m.position = 0
				m.duration = 0
				m.lastPosition = 0
				m.lastPositionAt = time.Time{}
				m.updatePresence()
				m.setStatus("Autoplay fetching suggestions…")
				return m, fetchAutoplayCmd(m.db)
			}

			if m.settings.AutoplayEnabled && m.autoplayFired {
				m.playerState = player.StateStopped
				m.player.Stop()
				m.position = 0
				m.duration = 0
				m.lastPosition = 0
				m.lastPositionAt = time.Time{}
				m.updatePresence()
				m.setStatus("Autoplay loading suggestions…")
				return m, nil
			}

			m.playerState = player.StateStopped
			m.player.Stop()
			m.position = 0
			m.duration = 0
			m.lastPosition = 0
			m.lastPositionAt = time.Time{}
			m.updatePresence()
			m.setStatus("Queue empty")
			return m, nil
		}

		m.queueCursor = m.queuePlaceOf(m.queue.CurrentIndex())
		m.clampQueueOffset()

		playCmd := m.resolveAndPlayCmd(t)
		if playCmd == nil {
			continue
		}
		return m, tea.Batch(playCmd, saveQueueCmd(m.db, m.queue))
	}
}

func (m Model) handleAutoplayResults(msg AutoplayResultsMsg) (tea.Model, tea.Cmd) {
	m.autoplayFired = false

	if len(msg.Tracks) == 0 {
		if m.playerState != player.StatePlaying {
			m.updatePresence()
		}
		m.setStatus("Autoplay: no suggestions available")
		return m, nil
	}

	for _, t := range msg.Tracks {
		m.queue.Add(t)
	}

	if m.playerState == player.StatePlaying {
		m.setStatus(fmt.Sprintf("Autoplay: %d suggestions added to queue", len(msg.Tracks)))
		return m, tea.Batch(saveQueueCmd(m.db, m.queue))
	}

	firstIdx := m.queue.Len() - len(msg.Tracks)
	if firstIdx >= 0 {
		m.queue.SetCurrentIndex(firstIdx)
		m.queueCursor = m.queuePlaceOf(firstIdx)
	}
	cmds := []tea.Cmd{saveQueueCmd(m.db, m.queue)}
	playCmd := m.resolveAndPlayCmd(msg.Tracks[0])
	if playCmd != nil {
		cmds = append(cmds, playCmd)
	}

	m.setStatus("Autoplay: playing suggestions")
	return m, tea.Batch(cmds...)
}

func (m Model) handleArtistLoaded(msg ArtistLoadedMsg) (tea.Model, tea.Cmd) {
	m.isLoadingArtist = false
	if msg.ForAlbum != "" {
		if msg.Error != nil || m.openAlbum == nil || m.openAlbum.BrowseID != msg.ForAlbum {
			return m, nil
		}
		a := msg.Artist
		m.openArtist = &a
		m.artistSongs = msg.Songs
		m.artistShowsAlbums = false
		m.artistArtURL = a.ThumbURL
		return m, nil
	}
	if msg.Seq != m.artistSeq {
		return m, nil
	}
	if msg.Error != nil {
		m.err = msg.Error
		m.setStatus("Cannot open artist: " + msg.Error.Error())
		return m, nil
	}
	a := msg.Artist
	m.openArtist = &a
	m.artistShowsAlbums = len(msg.Songs) == 0
	m.artistSongs = msg.Songs
	m.artistArtURL = a.ThumbURL
	m.openAlbum = nil
	m.albumTracks = nil
	m.albumMode = m.artistShowsAlbums
	m.resetStreamCursor()
	m.setStatus(fmt.Sprintf("%s — %d songs, %d releases  ([A] switch · [esc] back)",
		a.Name, len(msg.Songs), len(a.Albums)))

	var cmds []tea.Cmd
	if a.ThumbURL != m.albumArtURL {
		m.albumArtImg = nil
		m.albumArtURL = ""
		m.albumSeq++
		if c := loadAlbumArtCmd(a.ThumbURL, m.albumSeq); c != nil {
			cmds = append(cmds, c)
		}
	}
	return m, tea.Batch(cmds...)
}
