package gui

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ytmgo/internal/db"
	"ytmgo/internal/deps"
	"ytmgo/internal/downloader"
	"ytmgo/internal/library"
	"ytmgo/internal/lyrics"
	"ytmgo/internal/proc"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	"ytmgo/internal/settings"
	"ytmgo/internal/update"
	"ytmgo/internal/version"
	"ytmgo/internal/ytmusic"
	"ytmgo/internal/ytresolve"
)

type App struct {
	settings *settings.Settings
	mu       sync.Mutex
	q        *queue.Queue
	favs     []queue.Track

	search         func(query string, limit int) ([]search.Result, error)
	saveQueue      func(tracks []queue.Track, current int, shuffle, repeat, repeatAll bool) error
	saveSettings   func(*settings.Settings) error
	history        func(limit int) ([]string, error)
	plays          func(limit, offset int) ([]db.PlayHistoryEntry, error)
	clearPlays     func() error
	recommend      func(limit int, seeds []string) ([]search.Result, error)
	recordPlay     func(queue.Track) error
	saveFavs       func([]queue.Track) error
	album          func(browseID string) (ytmusic.Album, error)
	artist         func(browseID string) (ytmusic.ArtistPage, error)
	playlist       func(search.PlaylistRef) (title string, results []search.Result, missed int, err error)
	save           func(db.Saved) error
	unsave         func(kind, id string) error
	loadSaved      func(kind string) ([]db.Saved, error)
	pl             *playlistStore
	located        map[string]queue.Track
	pagesMu        sync.Mutex
	pageCache      map[string]cachedPage
	recordSource   func(db.Source) error
	sources        func(limit int) ([]db.Source, error)
	qver           int
	latest         func() (string, error)
	fetchInstaller func(tag, dir string, progress func(float64)) (string, error)

	discord  *discord
	lfm      lastfmAPI
	lfmToken string

	cachedLyrics func(trackID string) (text string, synced, found bool, err error)
	cacheLyrics  func(trackID, text string, synced bool) error
	fetchLyrics  func(trackID, title, artist string, durationSec int) (*lyrics.Lyrics, error)

	streamURL func(watchURL string) (string, error)
	open      func(path string) error

	fetchTool func(name string, progress func(done, total int64)) error
	toolMu    sync.Mutex
	quit      context.CancelFunc

	lib         []queue.Track
	scanMu      sync.Mutex
	scanLibrary func(downloads string, extra []string) ([]queue.Track, error)

	host          Host
	pollEvery     time.Duration
	dlMu          sync.Mutex
	dl            downloads
	newDownloader func(dir, format string) downloads
	localMu       sync.Mutex
	local         map[string]string
	art           map[string][]byte
	mediaBase     string
}

func New(d *db.DB) *App {
	s, err := d.LoadSettings()
	if err != nil {
		s = settings.Defaults()
	}
	q := queue.New()
	if tracks, shuffle, repeat, repeatAll, err := d.LoadQueue(); err == nil {
		q.LoadData(tracks, shuffle, repeat, repeatAll)
	}
	favs, err := d.LoadFavorites()
	if err != nil {
		favs = []queue.Track{}
	}
	ctx, quit := context.WithCancel(context.Background())
	return &App{
		quit: quit,
		fetchTool: func(name string, progress func(done, total int64)) error {
			if filepath.IsAbs(deps.Path(name)) || !deps.CanFetch(name) {
				return nil
			}
			return deps.Fetch(ctx, name, progress)
		},
		settings:     s,
		q:            q,
		favs:         favs,
		search:       search.Search,
		saveQueue:    d.SaveQueue,
		saveSettings: d.SaveSettings,
		history: func(limit int) ([]string, error) {
			entries, err := d.LoadPlayHistory(limit, 0)
			ids := make([]string, len(entries))
			for i, e := range entries {
				ids[i] = e.TrackID
			}
			return ids, err
		},
		recommend:      search.FetchRecommendations,
		recordPlay:     d.RecordPlay,
		plays:          d.LoadPlayHistory,
		clearPlays:     d.ClearPlayHistory,
		saveFavs:       d.SaveFavorites,
		lfm:            realLastFM,
		discord:        realDiscord,
		album:          ytmusic.AlbumTracks,
		artist:         ytmusic.Artist,
		latest:         update.Latest,
		fetchInstaller: update.FetchInstaller,
		playlist:       search.PlaylistTracks,
		pl: &playlistStore{list: d.LoadPlaylists, load: d.LoadPlaylist, create: d.CreatePlaylist,
			set: d.SetPlaylistTracks, rename: d.RenamePlaylist, remove: d.DeletePlaylist},
		save:         d.Save,
		unsave:       d.Unsave,
		loadSaved:    d.LoadSaved,
		recordSource: d.RecordSource,
		sources:      d.LoadSources,
		scanLibrary: func(downloads string, extra []string) ([]queue.Track, error) {
			cache, _ := d.LoadLibraryCache()
			tracks, updates, err := library.Scan(downloads, extra, cache)
			if err == nil {
				d.SaveLibraryCache(updates)
			}
			return tracks, err
		},
		cachedLyrics: d.LoadCachedLyrics,
		cacheLyrics:  d.SaveCachedLyrics,
		fetchLyrics:  lyrics.Fetch,
		streamURL:    ytresolve.StreamURL,
		open:         proc.Open,
		pollEvery:    250 * time.Millisecond,
		newDownloader: func(dir, format string) downloads {
			return downloader.New(dir, format)
		},
	}
}

func (a *App) Volume() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.DefaultVolume
}

func (a *App) SetVolume(v int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.DefaultVolume = min(max(v, 0), 100)
	a.saveSettings(a.settings)
}

func (a *App) Version() string { return version.Version }

type Found struct {
	Tracks   []queue.Track `json:"tracks"`
	Playlist string        `json:"playlist"`
	Missed   int           `json:"missed"`
}

func (a *App) Search(query string) (Found, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Found{Tracks: []queue.Track{}}, nil
	}
	if ref, ok := search.ParsePlaylist(query); ok {
		title, results, missed, err := a.playlist(ref)
		if err != nil {
			return Found{}, problem(err)
		}
		return Found{Tracks: a.mark(asTracks(results)), Playlist: title, Missed: missed}, nil
	}
	limit := a.settings.SearchLimit
	if limit <= 0 {
		limit = settings.Defaults().SearchLimit
	}
	results, err := a.search(query, limit)
	if err != nil {
		return Found{}, problem(err)
	}
	return Found{Tracks: a.mark(asTracks(results))}, nil
}

func asTracks(results []search.Result) []queue.Track {
	tracks := make([]queue.Track, len(results))
	for i, r := range results {
		tracks[i] = r.ToTrack()
	}
	return tracks
}

func (a *App) seeds() ([]string, error) {
	ids, err := a.history(search.SeedHistory)
	if err != nil {
		return nil, err
	}
	return search.Seeds(ids, search.SeedCount), nil
}

func (a *App) Recommendations() ([]queue.Track, error) {
	seeds, err := a.seeds()
	if err != nil {
		return nil, problem(err)
	}
	if len(seeds) == 0 {
		return []queue.Track{}, nil
	}
	limit := a.settings.SearchLimit
	if limit <= 0 {
		limit = settings.Defaults().SearchLimit
	}
	results, err := a.recommend(limit, seeds)
	if err != nil {
		return nil, problem(err)
	}
	return a.mark(asTracks(results)), nil
}

func (a *App) Played(t queue.Track) error {
	a.nowPlaying(t)
	return problem(a.recordPlay(t))
}

type SettingsView struct {
	SearchLimit    int      `json:"searchLimit"`
	PlaybackMode   int      `json:"playbackMode"`
	CopyMusicLinks bool     `json:"copyMusicLinks"`
	Discord        bool     `json:"discord"`
	Autoplay       bool     `json:"autoplay"`
	DownloadFormat string   `json:"downloadFormat"`
	DownloadDir    string   `json:"downloadDir"`
	LibraryFolders []string `json:"libraryFolders"`
}

func (a *App) Settings() SettingsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return SettingsView{
		SearchLimit: a.settings.SearchLimit, Autoplay: a.settings.AutoplayEnabled, PlaybackMode: a.settings.PlaybackMode,
		CopyMusicLinks: a.settings.CopyMusicLinks, Discord: a.settings.DiscordRPCEnabled,
		DownloadFormat: a.settings.DownloadFormat, DownloadDir: a.settings.ResolveDownloadDir(),
		LibraryFolders: append([]string{}, a.settings.ResolveLibraryDirs()...),
	}
}

func (a *App) SetPlaybackMode(mode int) int {
	if mode != settings.PlaybackHybrid && mode != settings.PlaybackOffline {
		mode = settings.PlaybackStream
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.PlaybackMode = mode
	a.saveSettings(a.settings)
	return mode
}

func (a *App) SetSearchLimit(n int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n = min(max((n+2)/5*5, 5), 100)
	a.settings.SearchLimit = n
	a.saveSettings(a.settings)
	return n
}
