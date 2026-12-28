package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"

	"ytmgo/internal/coverart"
	"ytmgo/internal/db"
	"ytmgo/internal/downloader"
	"ytmgo/internal/lastfm"
	"ytmgo/internal/library"
	"ytmgo/internal/lyrics"
	"ytmgo/internal/mpris"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	"ytmgo/internal/settings"
	"ytmgo/internal/update"
	"ytmgo/internal/visualizer"
	"ytmgo/internal/ytmusic"
	"ytmgo/internal/ytresolve"

	tea "github.com/charmbracelet/bubbletea"
)

const progressTickInterval = time.Second / 2

const playerTickInterval = 100 * time.Millisecond

func searchCmd(query string, limit int) tea.Cmd {
	return func() tea.Msg {
		results, err := search.Search(query, limit)
		if err != nil {
			return SearchResultsMsg{Error: err}
		}
		if results == nil {
			results = []search.Result{}
		}
		return SearchResultsMsg{Results: results}
	}
}

func playlistCmd(ref search.PlaylistRef) tea.Cmd {
	return func() tea.Msg {
		title, results, missed, err := search.PlaylistTracks(ref)
		if err != nil {
			return SearchResultsMsg{Error: err}
		}
		notice := fmt.Sprintf("%s — %d tracks", title, len(results))
		if missed > 0 {
			notice = fmt.Sprintf("%s — %d tracks, %d not found on YouTube",
				title, len(results), missed)
		}
		return SearchResultsMsg{Results: results, Notice: notice, Title: title}
	}
}

func lastfmTrack(t queue.Track) lastfm.Track {
	return lastfm.Track{Artist: t.Artist, Title: t.Title, Album: t.Album, Duration: t.DurationSec}
}

func lastfmNowPlayingCmd(sessionKey string, t queue.Track) tea.Cmd {
	return func() tea.Msg {
		if err := lastfm.NowPlaying(sessionKey, lastfmTrack(t)); err != nil {
			return LastFMErrMsg{Op: "now playing", Error: err}
		}
		return nil
	}
}

func lastfmScrobbleCmd(sessionKey string, t queue.Track, startedAt time.Time) tea.Cmd {
	return func() tea.Msg {
		if err := lastfm.Scrobble(sessionKey, lastfmTrack(t), startedAt); err != nil {
			return LastFMErrMsg{Op: "scrobble", Error: err}
		}
		return nil
	}
}

func lastfmTokenCmd() tea.Cmd {
	return func() tea.Msg {
		tok, err := lastfm.GetToken()
		return LastFMTokenMsg{Token: tok, Error: err}
	}
}

func lastfmSessionCmd(token string, polled bool) tea.Cmd {
	return func() tea.Msg {
		sess, err := lastfm.GetSession(token)
		return LastFMSessionMsg{Session: sess, Error: err, Polled: polled}
	}
}

const lastfmPollInterval = 3 * time.Second

const lastfmPollTimeout = 10 * time.Minute

func lastfmPollCmd(token string) tea.Cmd {
	return tea.Tick(lastfmPollInterval, func(time.Time) tea.Msg {
		return LastFMPollMsg{Token: token}
	})
}

func historySeeds(database *db.DB, max int) []string {
	if database == nil {
		return nil
	}
	entries, err := database.LoadPlayHistory(search.SeedHistory, 0)
	if err != nil {
		return nil
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.TrackID
	}
	return search.Seeds(ids, max)
}

func fetchRecommendationsCmd(seq, limit int, db *db.DB) tea.Cmd {
	return func() tea.Msg {
		results, err := search.FetchRecommendations(limit, historySeeds(db, search.SeedCount))
		if err != nil {
			return RecommendationsMsg{Error: err, Seq: seq}
		}
		if results == nil {
			results = []search.Result{}
		}
		return RecommendationsMsg{Results: results, Seq: seq}
	}
}

func fetchAutoplayCmd(db *db.DB) tea.Cmd {
	const autoplayBatch = 1
	return func() tea.Msg {
		results, err := search.FetchRecommendations(autoplayBatch, historySeeds(db, search.SeedCount))
		if err != nil || len(results) == 0 {
			return nil
		}
		tracks := make([]queue.Track, len(results))
		for i, r := range results {
			tracks[i] = r.ToTrack()
		}
		return AutoplayResultsMsg{Tracks: tracks}
	}
}

func openAlbumCmd(a ytmusic.Album, seq int) tea.Cmd {
	return func() tea.Msg {
		full, err := ytmusic.AlbumTracks(a.BrowseID)
		if err != nil {
			return AlbumTracksMsg{Album: a, Error: err, Seq: seq}
		}
		tracks := search.AlbumResults(full)
		return AlbumTracksMsg{Album: full, Tracks: tracks, Seq: seq}
	}
}

func openArtistCmd(browseID string, seq int) tea.Cmd {
	return func() tea.Msg {
		a, err := ytmusic.Artist(browseID)
		if err != nil {
			return ArtistLoadedMsg{Error: err, Seq: seq}
		}
		songs := search.ArtistSongs(a)
		return ArtistLoadedMsg{Artist: a, Songs: songs, Seq: seq}
	}
}

func artistBehindAlbumCmd(artistBrowseID, albumBrowseID string) tea.Cmd {
	return func() tea.Msg {
		msg, ok := openArtistCmd(artistBrowseID, 0)().(ArtistLoadedMsg)
		if !ok || msg.Error != nil {
			return nil
		}
		msg.ForAlbum = albumBrowseID
		return msg
	}
}

func artistViaAlbumCmd(albumBrowseID string, seq int) tea.Cmd {
	return func() tea.Msg {
		alb, err := ytmusic.AlbumTracks(albumBrowseID)
		if err != nil {
			return ArtistLoadedMsg{Error: err, Seq: seq}
		}
		if alb.ArtistBrowseID == "" {
			return ArtistLoadedMsg{
				Error: fmt.Errorf("no artist page for %s", alb.Artist),
				Seq:   seq,
			}
		}
		return openArtistCmd(alb.ArtistBrowseID, seq)()
	}
}

type AlbumDownloadMsg struct {
	Album ytmusic.Album
	Dir   string
	Error error
}

func downloadAlbumCmd(a ytmusic.Album, parentDir string) tea.Cmd {
	return func() tea.Msg {
		full, err := ytmusic.AlbumTracks(a.BrowseID)
		if err != nil {
			return AlbumDownloadMsg{Album: a, Error: err}
		}
		dir := downloader.AlbumDir(parentDir, full.Artist, full.Title)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return AlbumDownloadMsg{Album: full, Error: err}
		}
		return AlbumDownloadMsg{Album: full, Dir: dir}
	}
}

func prefetchURLCmd(trackID, artist, title string) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
			}
		}()
		url, err := ytresolve.ResolveURL(artist, title)
		if err != nil || url == "" {
			return nil
		}
		return URLPrefetchedMsg{TrackID: trackID, URL: url}
	}
}

func checkUpdateCmd(currentVersion string) tea.Cmd {
	return func() tea.Msg {
		if currentVersion == "dev" || currentVersion == "" {
			return nil
		}
		latest, err := update.Latest()
		if err != nil || latest == "" {
			return nil
		}
		return UpdateCheckMsg{LatestVersion: latest}
	}
}

var quoteClient = &http.Client{Timeout: 10 * time.Second}

func fetchQuoteCmd(seq int) tea.Cmd {
	return func() tea.Msg {
		resp, err := quoteClient.Get("https://dummyjson.com/quotes/random")
		if err != nil {
			return nil
		}
		defer resp.Body.Close()
		var result struct {
			Quote  string `json:"quote"`
			Author string `json:"author"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil
		}
		if result.Quote == "" {
			return nil
		}
		return QuoteMsg{Quote: result.Quote, Author: result.Author, Seq: seq}
	}
}

func scanLibraryCmd(downloads string, extra []string, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		var cache library.DurationCache
		if database != nil {
			if c, err := database.LoadLibraryCache(); err == nil {
				cache = c
			}
		}
		tracks, updates, err := library.Scan(downloads, extra, cache)
		if err != nil {
			return LibraryScanMsg{Tracks: []queue.Track{}}
		}
		if database != nil && len(updates) > 0 {
			_ = database.SaveLibraryCache(updates)
		}
		return LibraryScanMsg{Tracks: tracks}
	}
}

func positionCmd(p *player.Player) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		pos, ok := <-p.Positions()
		if !ok {
			return nil
		}
		return PositionMsg{Position: pos.Position, Duration: pos.Duration}
	}
}

func endedCmd(p *player.Player) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		return SongEndedMsg{Natural: <-p.Ended()}
	}
}

func mprisInitCmd() tea.Cmd {
	return func() tea.Msg {
		svc, err := mpris.Start()
		if err != nil {
			return nil
		}
		return MprisReadyMsg{Svc: svc}
	}
}

func listenMprisCmd(svc *mpris.Service) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		cmd, ok := <-svc.Commands()
		if !ok {
			return nil
		}
		return MprisCmdMsg{Cmd: cmd}
	}
}

func vizFrameCmd(v *visualizer.Visualizer) tea.Cmd {
	if v == nil {
		return nil
	}
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		f, ok := <-v.Frames()
		if !ok {
			return VizStoppedMsg{Err: v.Err()}
		}
		return VizFrameMsg{Frame: f}
	}
}

func loadAlbumArtCmd(url string, seq int) tea.Cmd {
	if url == "" {
		return nil
	}
	return func() tea.Msg {
		img, err := coverart.Load(url)
		return AlbumArtLoadedMsg{URL: url, Img: img, Err: err, Seq: seq}
	}
}

func loadCoverCmd(url string) tea.Cmd {
	return func() tea.Msg {
		img, err := coverart.Load(url)
		return CoverLoadedMsg{URL: url, Img: img, Err: err}
	}
}

func fetchLyricsCmd(t queue.Track, seq int, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		if database != nil && t.ID != "" {
			if text, synced, found, err := database.LoadCachedLyrics(t.ID); err == nil && found {
				return lyricsMsgFromCache(t.ID, text, synced, seq)
			}
		}
		l, err := lyrics.Fetch(t.ID, t.Title, t.Artist, t.DurationSec)
		if err != nil {
			if errors.Is(err, lyrics.ErrNotFound) && database != nil && t.ID != "" {
				_ = database.SaveCachedLyrics(t.ID, "", false)
			}
			return LyricsLoadedMsg{TrackID: t.ID, Error: err, Seq: seq}
		}
		if database != nil && t.ID != "" {
			_ = database.SaveCachedLyrics(t.ID, l.Raw, l.Synced)
		}
		return LyricsLoadedMsg{TrackID: t.ID, Lyrics: l, Seq: seq}
	}
}

func lyricsMsgFromCache(trackID, text string, synced bool, seq int) LyricsLoadedMsg {
	if text == "" {
		return LyricsLoadedMsg{TrackID: trackID, Seq: seq}
	}
	return LyricsLoadedMsg{TrackID: trackID, Lyrics: lyrics.FromText(text, synced), Seq: seq}
}

func tickCmd() tea.Cmd {
	return tea.Tick(progressTickInterval, func(_ time.Time) tea.Msg {
		return tickMsg{}
	})
}

func playerTickCmd() tea.Cmd {
	return tea.Tick(playerTickInterval, func(_ time.Time) tea.Msg {
		return playerTickMsg{}
	})
}

func (m *Model) loadLyricsCmd(t queue.Track) tea.Cmd {
	if !m.lyricsOn {
		return nil
	}
	if t.ID == "" || (t.ID == m.lyricsTrackID && (m.lyricsLoading || len(m.lyricLines) > 0)) {
		return nil
	}
	m.lyricsSeq++
	m.lyricsTrackID = t.ID
	m.lyricsLoading = true
	m.lyricsErr = ""
	m.lyricLines = nil
	m.lyricsSynced = false
	m.lyricsOffset = 0
	m.lyricsFollow = true
	return fetchLyricsCmd(t, m.lyricsSeq, m.db)
}

func saveSettingsCmd(database *db.DB, s *settings.Settings) tea.Cmd {
	return func() tea.Msg {
		if database == nil {
			return SettingsSavedMsg{Error: fmt.Errorf("db not ready")}
		}
		if err := database.SaveSettings(s); err != nil {
			return SettingsSavedMsg{Error: err}
		}
		return SettingsSavedMsg{}
	}
}

func initQueueFavoritesCmd(database *db.DB) tea.Cmd {
	return func() tea.Msg {
		if database == nil {
			return DbReadyMsg{Error: fmt.Errorf("db not initialized")}
		}
		tracks, shuffle, repeat, repeatAll, err := database.LoadQueue()
		if err != nil {
			return DbReadyMsg{Error: err}
		}
		favs, err := database.LoadFavorites()
		if err != nil {
			return DbReadyMsg{Error: err}
		}
		artists, _ := database.LoadSaved("artist")
		albums, _ := database.LoadSaved("album")
		return DbReadyMsg{
			QueueTracks: tracks,
			Shuffle:     shuffle,
			Repeat:      repeat,
			RepeatAll:   repeatAll,
			Favorites:   favs,
			Artists:     artists,
			Albums:      albums,
		}
	}
}

func recordPlayCmd(database *db.DB, t queue.Track) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		if database == nil {
			return nil
		}
		if err := database.RecordPlay(t); err != nil {
			return PlayRecordedMsg{Error: err}
		}
		return PlayRecordedMsg{}
	}
}

func saveQueueCmd(database *db.DB, q *queue.Queue) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		if database == nil {
			return nil
		}
		tracks := q.Tracks()
		if err := database.SaveQueue(tracks, q.CurrentIndex(), q.IsShuffle(), q.IsRepeat(), q.IsRepeatAll()); err != nil {
			return nil
		}
		return nil
	}
}

func saveFavoritesCmd(database *db.DB, favorites []queue.Track) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		if database == nil {
			return nil
		}
		if err := database.SaveFavorites(favorites); err != nil {
			return nil
		}
		return nil
	}
}

func downloadCmd(d *downloader.Downloader) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() { recover() }()
		evt, ok := <-d.Progress()
		if !ok {
			return nil
		}
		return DownloadProgressMsg{
			TrackID:  evt.TrackID,
			Title:    evt.Title,
			Uploader: evt.Uploader,
			Progress: evt.Progress,
			Status:   evt.Status,
			Done:     evt.Status == downloader.StatusDone || evt.Status == downloader.StatusSkipped,
			FilePath: evt.FilePath,
			Error:    evt.Err,
		}
	}
}

func resolveURLCmd(artist, title string, pr *pendingDownloadResolve) tea.Cmd {
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = URLResolvedMsg{
					Error:   fmt.Errorf("resolve panic: %v", r),
					Action:  pr.Action,
					TrackID: pr.TrackID,
					Title:   pr.Title,
					Track:   pr.Track,
				}
			}
		}()
		url, err := ytresolve.ResolveURL(artist, title)
		return URLResolvedMsg{
			URL:      url,
			Error:    err,
			Action:   pr.Action,
			TrackID:  pr.TrackID,
			Title:    pr.Title,
			Uploader: pr.Uploader,
			CoverURL: pr.CoverURL,
			Track:    pr.Track,
		}
	}
}

func runUpdateCmd() tea.Cmd {
	install := exec.Command("bash", "-c", "curl -fsSL https://anas1412.github.io/ytmgo/install.sh | bash")
	return tea.ExecProcess(install, func(err error) tea.Msg {
		if err != nil {
			return UpdateResultMsg{Error: fmt.Errorf("update failed: %w", err)}
		}
		return UpdateResultMsg{}
	})
}
