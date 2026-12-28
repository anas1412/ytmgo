package tui

import (
	"fmt"
	"ytmgo/internal/db"
	"ytmgo/internal/mpris"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	ver "ytmgo/internal/version"
	"ytmgo/internal/ytmusic"

	tea "github.com/charmbracelet/bubbletea"
)

func historyEntryTrack(e db.PlayHistoryEntry) queue.Track {
	t := queue.Track{ID: e.TrackID, Title: e.Title, Artist: e.Artist, CoverURL: e.CoverURL}
	if ytmusic.IsVideoID(e.TrackID) {
		t.URL = ytmusic.WatchURL(e.TrackID)
	}
	return t
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tickCmd(), initQueueFavoritesCmd(m.db), fetchQuoteCmd(m.quoteSeq), fetchRecommendationsCmd(m.recsSeq, m.settings.SearchLimit, m.db), scanLibraryCmd(m.downloadDir(), m.settings.ResolveLibraryDirs(), m.db), checkUpdateCmd(ver.Version), discordRPCInitCmd(m.settings.DiscordRPCEnabled), mprisInitCmd())
}

const coverSendFrames = 3

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.coverSendN > 0 {
		m.coverSendN--
	}
	if m.coverClearN > 0 {
		m.coverClearN--
	}
	if m.albumArtSendN > 0 {
		m.albumArtSendN--
	}
	if m.albumArtClearN > 0 {
		m.albumArtClearN--
	}

	wasVisible := m.npVisible()
	wasCover := m.coverOnScreen()
	wasAlbumArt := m.albumArtOnScreen()
	updated, cmd := m.dispatch(msg)
	next, ok := updated.(Model)
	if !ok {
		return updated, cmd
	}
	if sync := next.syncNowPlaying(wasVisible); sync != nil {
		cmd = tea.Batch(cmd, sync)
	}
	if next.pickingFolder {
		if _, isKey := msg.(tea.KeyMsg); !isKey {
			var pc tea.Cmd
			next.folderPicker, pc = next.folderPicker.Update(msg)
			cmd = tea.Batch(cmd, pc)
		}
	}
	if now := next.coverOnScreen(); now != wasCover {
		if now {
			next.coverSendN = coverSendFrames
		} else {
			next.coverClearN = coverSendFrames
			next.coverSendN = 0
		}
	}
	if now := next.albumArtOnScreen(); now != wasAlbumArt {
		if now {
			next.albumArtSendN = coverSendFrames
		} else {
			next.albumArtClearN = coverSendFrames
			next.albumArtSendN = 0
		}
	}
	return next, cmd
}

func (m Model) dispatch(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !m.ready {
			m.ready = true
		}

		m.searchInput.Width = searchInputWidth(m.width)
		m.settingsEditInput.Width = searchInputWidth(m.width)
		if m.pickingFolder {
			m.folderPicker.Height = m.pickerHeight()
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case SearchResultsMsg:
		return m.handleSearchResults(msg)

	case RecommendationsMsg:
		return m.handleRecommendations(msg)

	case AlbumTracksMsg:
		return m.handleAlbumTracks(msg)

	case ArtistLoadedMsg:
		return m.handleArtistLoaded(msg)

	case AlbumDownloadMsg:
		return m.handleAlbumDownload(msg)

	case LibraryScanMsg:
		return m.handleLibraryScan(msg)

	case UpdateCheckMsg:
		return m.handleUpdateCheck(msg)

	case UpdateResultMsg:
		return m.handleUpdateResult(msg)

	case QuoteMsg:
		return m.handleQuote(msg)

	case SettingsSavedMsg:
		return m.handleSettingsSaved(msg)

	case LastFMTokenMsg:
		return m.handleLastFMToken(msg)
	case LastFMSessionMsg:
		return m.handleLastFMSession(msg)
	case LastFMPollMsg:
		return m.handleLastFMPoll(msg)
	case LastFMErrMsg:
		return m.handleLastFMErr(msg)

	case DbReadyMsg:
		if msg.Error != nil {
			m.err = msg.Error
			return m, nil
		}
		m.queue.LoadData(msg.QueueTracks, msg.Shuffle, msg.Repeat, msg.RepeatAll)
		m.favorites = msg.Favorites
		m.favoriteSet = make(map[string]bool, len(msg.Favorites))
		for _, ft := range msg.Favorites {
			m.favoriteSet[ft.ID] = true
		}
		m.savedArtists, m.savedAlbums = msg.Artists, msg.Albums
		m.setStatus(fmt.Sprintf("Loaded %d tracks and %d favorites",
			len(msg.QueueTracks), len(msg.Favorites)))
		return m, nil

	case PlayRecordedMsg:
		if msg.Error != nil {
			m.err = msg.Error
		}
		return m, nil

	case URLResolvedMsg:
		return m.handleURLResolved(msg)

	case DownloadProgressMsg:
		return m.handleDownloadProgress(msg)

	case PositionMsg:
		return m.handlePosition(msg)

	case SongEndedMsg:
		return m.handleSongEnded(msg)

	case AutoplayResultsMsg:
		return m.handleAutoplayResults(msg)

	case MprisReadyMsg:
		m.mpris = msg.Svc
		m.updateMPRIS()
		return m, listenMprisCmd(m.mpris)

	case MprisCmdMsg:
		var cmd tea.Cmd
		switch msg.Cmd {
		case mpris.CmdPlayPause:
			cmd = m.togglePlayPause()
		case mpris.CmdPlay:
			if m.playerState == player.StatePaused {
				cmd = m.togglePlayPause()
			}
		case mpris.CmdPause:
			if m.playerState == player.StatePlaying {
				cmd = m.togglePlayPause()
			}
		case mpris.CmdStop:
			if m.player != nil {
				m.player.Stop()
			}
			m.playerState = player.StateStopped
			m.position = 0
			m.updatePresence()
		case mpris.CmdNext:
			cmd = m.nextTrack()
		case mpris.CmdPrev:
			cmd = m.prevTrack()
		}
		return m, tea.Batch(cmd, listenMprisCmd(m.mpris))

	case VizFrameMsg:
		if !m.npOn {
			return m, nil
		}
		m.vizFrame = msg.Frame
		return m, vizFrameCmd(m.viz)

	case VizStoppedMsg:
		if m.viz == nil {
			return m, nil
		}
		m.viz.Close()
		m.viz = nil
		m.vizFrame = nil
		if msg.Err != nil {
			m.setStatus("Spectrum stopped: " + msg.Err.Error())
		}
		return m, m.resumePlayerTick()

	case AlbumArtLoadedMsg:
		if msg.Seq != m.albumSeq || msg.Err != nil {
			return m, nil
		}
		m.albumArtImg = msg.Img
		m.albumArtURL = msg.URL
		m.albumArtSendN = coverSendFrames
		return m, nil

	case CoverLoadedMsg:
		if msg.URL != m.desiredCoverURL() {
			return m, nil
		}
		m.coverLoading = false
		if msg.Err != nil {
			m.coverErr = msg.Err.Error()
			return m, nil
		}
		m.coverImg = msg.Img
		m.coverURL = msg.URL
		m.coverErr = ""
		m.coverClearN = coverSendFrames
		m.coverSendN = coverSendFrames
		return m, nil

	case LyricsLoadedMsg:
		return m.handleLyricsLoaded(msg)

	case URLPrefetchedMsg:
		return m.handleURLPrefetched(msg)

	case tickMsg:
		return m.handleTick(msg)

	case playerTickMsg:
		return m.handlePlayerTick(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) playSelectedQueueItem() tea.Cmd {
	if m.queue.Len() == 0 {
		return nil
	}
	if m.queueCursor < 0 {
		m.queueCursor = 0
	} else if m.queueCursor >= m.queue.Len() {
		m.queueCursor = m.queue.Len() - 1
	}

	idx := m.selectedQueueIndex()
	t := m.queue.Tracks()[idx]
	m.queue.SetCurrentIndex(idx)
	m.queueCursor = m.queuePlaceOf(idx)

	return m.resolveAndPlayCmd(t)
}
