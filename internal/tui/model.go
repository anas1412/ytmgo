package tui

import (
	"image"
	"os"
	"strings"
	"time"

	"ytmgo/internal/db"
	"ytmgo/internal/discordrpc"
	"ytmgo/internal/downloader"
	"ytmgo/internal/lastfm"
	"ytmgo/internal/lyrics"
	"ytmgo/internal/mpris"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	"ytmgo/internal/settings"
	"ytmgo/internal/visualizer"
	"ytmgo/internal/ytmusic"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type Page int

const (
	PageStream Page = iota
	PageFavorites
	PageLibrary
	PageHistory
	PageDownloads
	PagePlaylists
	PageSettings
)

type Panel int

const (
	PanelSearch Panel = iota
	PanelQueue
)

type (
	PositionMsg struct {
		Position float64
		Duration float64
	}

	SongEndedMsg struct{ Natural bool }

	DownloadProgressMsg struct {
		TrackID  string
		Title    string
		Uploader string
		Progress float64
		Status   downloader.Status
		Done     bool
		FilePath string
		Error    error
	}

	URLResolvedMsg struct {
		URL      string
		Error    error
		TrackID  string
		Title    string
		Uploader string
		CoverURL string
		Action   string
		Track    queue.Track
	}

	URLPrefetchedMsg struct {
		TrackID string
		URL     string
	}

	SearchResultsMsg struct {
		Results []search.Result
		Error   error
		Notice  string
		Title   string
	}

	RecommendationsMsg struct {
		Results []search.Result
		Error   error
		Seq     int
	}

	ArtistLoadedMsg struct {
		Artist   ytmusic.ArtistPage
		Songs    []search.Result
		Error    error
		Seq      int
		ForAlbum string
	}

	AlbumTracksMsg struct {
		Album  ytmusic.Album
		Tracks []search.Result
		Error  error
		Seq    int
	}

	LibraryScanMsg struct {
		Tracks []queue.Track
	}

	SettingsSavedMsg struct {
		Error error
	}

	LastFMTokenMsg struct {
		Token string
		Error error
	}

	LastFMSessionMsg struct {
		Session lastfm.Session
		Error   error
		Polled  bool
	}

	LastFMPollMsg struct {
		Token string
	}

	LastFMErrMsg struct {
		Op    string
		Error error
	}

	UpdateCheckMsg struct {
		LatestVersion string
	}

	UpdateResultMsg struct {
		Error error
	}

	QuoteMsg struct {
		Quote  string
		Author string
		Seq    int
	}

	DbReadyMsg struct {
		QueueTracks []queue.Track
		Shuffle     bool
		Repeat      bool
		RepeatAll   bool
		Favorites   []queue.Track
		Artists     []db.Saved
		Albums      []db.Saved
		Error       error
	}

	PlayRecordedMsg struct {
		Error error
	}

	AutoplayResultsMsg struct {
		Tracks []queue.Track
	}

	MprisReadyMsg struct {
		Svc *mpris.Service
	}

	MprisCmdMsg struct {
		Cmd mpris.Command
	}

	VizFrameMsg struct {
		Frame visualizer.Frame
	}

	VizStoppedMsg struct {
		Err error
	}

	CoverLoadedMsg struct {
		URL string
		Img image.Image
		Err error
	}

	AlbumArtLoadedMsg struct {
		URL string
		Img image.Image
		Err error
		Seq int
	}

	LyricsLoadedMsg struct {
		TrackID string
		Lyrics  *lyrics.Lyrics
		Error   error
		Seq     int
	}
)

type tickMsg struct{}

type playerTickMsg struct{}

type pendingDownloadResolve struct {
	TrackID     string
	Title       string
	Uploader    string
	CoverURL    string
	DownloadDir string
	Track       queue.Track
	Action      string
}

type Model struct {
	width  int
	height int
	ready  bool

	activePage  Page
	activePanel Panel
	quitting    bool

	confirmAction string
	confirmData   string

	searchInput     textinput.Model
	searchFocused   bool
	searchCursor    int
	searchOffset    int
	results         []search.Result
	recommendations []search.Result
	isSearching     bool

	albumMode         bool
	albums            []ytmusic.Album
	openArtist        *ytmusic.ArtistPage
	artistShowsAlbums bool
	isLoadingArtist   bool
	browseLoadingName string
	artistSeq         int
	artistSongs       []search.Result
	artistArtURL      string
	preBrowseCursor   int
	preBrowseOffset   int

	openAlbum              *ytmusic.Album
	albumTracks            []search.Result
	isLoadingAlbum         bool
	albumSeq               int
	albumCoverURL          string
	showingRecommendations bool
	recsLoaded             bool
	recsSeq                int
	updateAvailable        string
	updateCheckManual      bool

	library       []queue.Track
	libraryCursor int
	libraryOffset int
	libraryLoaded bool

	favorites    []queue.Track
	favCursor    int
	favOffset    int
	favoriteSet  map[string]bool
	favTab       int
	savedArtists []db.Saved
	savedAlbums  []db.Saved
	savedCursor  int
	savedOffset  int

	playlists    []db.PlaylistInfo
	plOpen       *db.Playlist
	plCursor     int
	plOffset     int
	plPick       *plPicker
	resultsTitle string

	history       []db.PlayHistoryEntry
	historyCursor int
	historyOffset int
	historyLoaded bool

	db *db.DB

	queue       *queue.Queue
	queueCursor int
	queueOffset int

	player      *player.Player
	playerState player.State
	position    float64
	duration    float64
	volume      int

	lastPosition   float64
	lastPositionAt time.Time

	positionListening bool
	endedListening    bool
	playerTicking     bool

	autoplayFired bool

	failedInARow int

	lastClickAt    time.Time
	lastClickY     int
	lastClickPanel Panel

	downloader *downloader.Downloader

	mpris *mpris.Service

	scrobbleStart time.Time
	scrobbled     bool
	lastfmToken   string

	folderPicker  filepicker.Model
	pickingFolder bool
	lastfmTokenAt time.Time

	npOn         bool
	viz          *visualizer.Visualizer
	vizFrame     visualizer.Frame
	coverImg     image.Image
	coverURL     string
	coverLoading bool
	coverErr     string
	coverSendN   int
	coverClearN  int

	albumArtImg    image.Image
	albumArtURL    string
	albumArtSendN  int
	albumArtClearN int

	lyricsOn      bool
	lyricLines    []lyrics.Line
	lyricsSynced  bool
	lyricsTrackID string
	lyricsLoading bool
	lyricsErr     string
	lyricsSeq     int
	lyricsOffset  int
	lyricsFollow  bool

	pendingResolve *pendingDownloadResolve

	resolvedURLs map[string]string

	settings          *settings.Settings
	settingsCursor    int
	settingsOffset    int
	settingsEditField bool
	settingsEditInput textinput.Model

	statusMessage      string
	statusMessageSetAt time.Time
	err                error

	currentQuote string
	fallbackIdx  int
	quoteSeq     int
	tipIndex     int
	tickCount    int
}

func (m *Model) setStatus(msg string) {
	m.statusMessage = msg
	if msg == "" {
		m.statusMessageSetAt = time.Time{}
	} else {
		m.statusMessageSetAt = time.Now()
	}
}

func (m *Model) clearStatus() {
	m.statusMessage = ""
	m.statusMessageSetAt = time.Time{}
}

func InitialModel() Model {
	ti := textinput.New()
	ti.Placeholder = "Search"
	ti.PromptStyle = textinputStyle
	ti.TextStyle = textinputStyle
	ti.PlaceholderStyle = textinputPlaceholder
	ti.CharLimit = 80
	ti.Width = searchInputWidth(searchBoxMin * 3)

	sti := textinput.New()
	sti.Placeholder = ""
	sti.PromptStyle = textinputStyle
	sti.TextStyle = textinputStyle
	sti.PlaceholderStyle = textinputPlaceholder
	sti.CharLimit = 200
	sti.Width = 40

	var database *db.DB
	defSettings := settings.Defaults()
	database, err := db.Open()
	if err == nil {
		if s, err := database.LoadSettings(); err == nil {
			defSettings = s
		}
	}
	if defSettings.DefaultVolume < 1 {
		defSettings.DefaultVolume = 80
	}
	ApplyTheme(ParseTheme(defSettings.Theme))
	vol := defSettings.DefaultVolume

	return Model{
		activePage:             PageStream,
		npOn:                   defSettings.VisualizerOn,
		lyricsOn:               defSettings.LyricsOn,
		activePanel:            PanelSearch,
		searchInput:            ti,
		results:                []search.Result{},
		favorites:              []queue.Track{},
		favoriteSet:            map[string]bool{},
		history:                []db.PlayHistoryEntry{},
		queue:                  queue.New(),
		playerState:            player.StateStopped,
		volume:                 vol,
		showingRecommendations: true,
		settings:               defSettings,
		settingsEditInput:      sti,
		currentQuote:           fallbackQuotes[0],
		db:                     database,
		resolvedURLs:           map[string]string{},
	}
}

func (m *Model) startTrackPlayback(playURL string, t queue.Track) tea.Cmd {
	m.duration = float64(t.DurationSec)
	m.position = 0
	m.setStatus("Now playing: " + t.Title)
	m.lastPosition = 0
	m.lastPositionAt = time.Now()
	m.ensurePlayer()
	if err := m.player.Play(playURL); err != nil {
		m.err = err
		m.playerState = player.StateStopped
		return nil
	}
	m.failedInARow = 0
	m.playerState = m.player.State()
	m.updatePresence()
	var cmds []tea.Cmd
	if !m.positionListening {
		m.positionListening = true
		cmds = append(cmds, positionCmd(m.player))
	}
	if !m.endedListening {
		m.endedListening = true
		cmds = append(cmds, endedCmd(m.player))
	}
	if !m.playerTicking {
		m.playerTicking = true
		cmds = append(cmds, playerTickCmd())
	}
	if m.db != nil {
		cmds = append(cmds, recordPlayCmd(m.db, t))
	}
	m.scrobbleStart = time.Now()
	m.scrobbled = false
	if m.settings.LastFMSessionKey != "" {
		cmds = append(cmds, lastfmNowPlayingCmd(m.settings.LastFMSessionKey, t))
	}
	if cmd := m.refreshCoverCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.loadLyricsCmd(t); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if next, ok := m.queue.PeekNext(); ok {
		if cmd := m.prefetchCmd(next); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) resolveAndPlayCmd(t queue.Track) tea.Cmd {
	if t.Downloaded && t.FilePath != "" {
		if _, err := os.Stat(t.FilePath); err == nil {
			m.pendingResolve = nil
			return m.startTrackPlayback(t.FilePath, t)
		}
	}

	if t.URL != "" {
		m.pendingResolve = nil
		return m.startTrackPlayback(t.URL, t)
	}

	if url, ok := m.resolvedURLs[t.ID]; ok && url != "" {
		m.pendingResolve = nil
		return m.startTrackPlayback(url, t)
	}

	if m.db != nil {
		url, err := m.db.LoadCachedURL(t.ID)
		if err == nil && url != "" {
			m.resolvedURLs[t.ID] = url
			m.pendingResolve = nil
			return m.startTrackPlayback(url, t)
		}
	}

	m.pendingResolve = &pendingDownloadResolve{
		TrackID: t.ID,
		Track:   t,
		Title:   t.Title,
		Action:  "play",
	}
	m.setStatus("Fetching URL…")
	return resolveURLCmd(t.Artist, t.Title, m.pendingResolve)
}

func (m *Model) prefetchCmd(t queue.Track) tea.Cmd {
	if t.Downloaded && t.FilePath != "" {
		return nil
	}
	if t.URL != "" {
		return nil
	}
	if _, ok := m.resolvedURLs[t.ID]; ok {
		return nil
	}
	if m.db != nil {
		url, err := m.db.LoadCachedURL(t.ID)
		if err == nil && url != "" {
			m.resolvedURLs[t.ID] = url
			return nil
		}
	}
	return prefetchURLCmd(t.ID, t.Artist, t.Title)
}

func (m Model) streamShowsTracks() bool {
	return m.openAlbum != nil || (m.openArtist != nil && !m.artistShowsAlbums)
}

func (m Model) streamTracks() []search.Result {
	if m.openAlbum != nil {
		return m.albumTracks
	}
	return filterResults(m.artistSongs, m.artistFilter())
}

func (m Model) streamAlbums() []ytmusic.Album {
	if m.openArtist != nil && m.openAlbum == nil {
		return filterAlbums(m.openArtist.Albums, m.artistFilter())
	}
	return m.albums
}

func (m Model) artistFilter() string {
	if m.activePage != PageStream || m.openArtist == nil || m.openAlbum != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(m.searchInput.Value()))
}

func filterResults(in []search.Result, q string) []search.Result {
	if q == "" {
		return in
	}
	out := make([]search.Result, 0, len(in))
	for _, r := range in {
		if strings.Contains(strings.ToLower(r.Title), q) ||
			strings.Contains(strings.ToLower(r.Uploader), q) ||
			strings.Contains(strings.ToLower(r.Album), q) {
			out = append(out, r)
		}
	}
	return out
}

func filterAlbums(in []ytmusic.Album, q string) []ytmusic.Album {
	if q == "" {
		return in
	}
	out := make([]ytmusic.Album, 0, len(in))
	for _, a := range in {
		if strings.Contains(strings.ToLower(a.Title), q) ||
			strings.Contains(strings.ToLower(a.Year), q) {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) streamListLen() int {
	switch {
	case m.streamShowsTracks():
		return len(m.streamTracks())
	case m.albumMode:
		return len(m.streamAlbums())
	default:
		return len(m.results)
	}
}

func (m *Model) resetStreamCursor() {
	m.searchCursor = 0
	m.searchOffset = 0
}

func (m *Model) saveBrowseRestore() {
	if m.openArtist != nil || m.openAlbum != nil {
		return
	}
	m.preBrowseCursor = m.searchCursor
	m.preBrowseOffset = m.searchOffset
}

func (m *Model) restoreBrowseRestore() {
	if n := len(m.results); n > 0 && m.preBrowseCursor >= n {
		m.preBrowseCursor = n - 1
	}
	if m.preBrowseCursor < 0 {
		m.preBrowseCursor = 0
	}
	m.searchCursor = m.preBrowseCursor
	m.searchOffset = m.preBrowseOffset
	m.clampSearchOffset()
}

func (m *Model) showRecommendations() tea.Cmd {
	m.showingRecommendations = true
	m.recsLoaded = false
	m.searchCursor = 0
	m.searchOffset = 0
	m.isSearching = false
	m.err = nil
	if len(m.recommendations) > 0 {
		m.results = m.recommendations
		return nil
	}
	m.recsSeq++
	m.results = nil
	m.setStatus("Loading recommendations…")
	return fetchRecommendationsCmd(m.recsSeq, m.settings.SearchLimit, m.db)
}

func (m *Model) setVolumeTo(v int) tea.Cmd {
	m.volume = min(100, max(0, v))
	if m.player != nil {
		m.player.SetVolume(m.volume)
	}
	m.settings.DefaultVolume = m.volume
	m.updateMPRIS()
	return saveSettingsCmd(m.db, m.settings)
}

func (m *Model) changeVolume(delta int) tea.Cmd {
	return m.setVolumeTo(m.volume + delta)
}

func (m *Model) updatePresence() {
	m.updateDiscordRPC()
	m.updateMPRIS()
}

func (m *Model) updateMPRIS() {
	if m.mpris == nil {
		return
	}
	snap := mpris.Snapshot{
		Position: m.position,
		Duration: m.duration,
		Volume:   m.volume,
		Shuffle:  m.queue.IsShuffle(),
		LoopOne:  m.queue.IsRepeat(),
		LoopAll:  m.queue.IsRepeatAll(),
	}
	if t, ok := m.queue.Current(); ok && m.playerState != player.StateStopped {
		snap.TrackID = t.ID
		snap.Title = t.Title
		snap.Artist = t.Artist
		snap.CoverURL = t.CoverURL
		if snap.Duration == 0 {
			snap.Duration = float64(t.DurationSec)
		}
		snap.Playing = m.playerState == player.StatePlaying
		snap.Paused = m.playerState == player.StatePaused
	}
	m.mpris.Publish(snap)
}

func (m *Model) updateDiscordRPC() {
	if !m.settings.DiscordRPCEnabled {
		discordrpc.Close()
		return
	}
	t, ok := m.queue.Current()
	if !ok || m.playerState == player.StateStopped || t.Title == "" {
		discordrpc.ShowIdle()
		return
	}
	discordrpc.Update(t, m.playerState, m.position)
}

func (m Model) desiredCoverURL() string {
	if t, ok := m.queue.Current(); ok {
		return t.CoverURL
	}
	return ""
}

func (m *Model) refreshCoverCmd() tea.Cmd {
	url := m.desiredCoverURL()
	if url == "" {
		m.coverImg = nil
		m.coverURL = ""
		return nil
	}
	if url == m.coverURL {
		return nil
	}
	m.coverLoading = true
	m.coverErr = ""
	return loadCoverCmd(url)
}

func (m *Model) reinitDiscordRPC() {
	discordrpc.Close()
	if m.settings.DiscordRPCEnabled {
		discordrpc.Init()
		m.updatePresence()
	}
}

func discordRPCInitCmd(enabled bool) tea.Cmd {
	if !enabled {
		return nil
	}
	return func() tea.Msg {
		if err := discordrpc.Init(); err != nil {
			return nil
		}
		discordrpc.ShowIdle()
		return nil
	}
}

var fallbackQuotes = []string{
	`"Music is the shorthand of emotion" — Leo Tolstoy`,
	`"Without music, life would be a mistake" — Friedrich Nietzsche`,
	`"One good thing about music, when it hits you, you feel no pain" — Bob Marley`,
	`"Music can change the world" — Beethoven`,
	`"Where words fail, music speaks" — Hans Christian Andersen`,
	`"Life is like jazz — best when you improvise" — George Gershwin`,
	`"Music is the universal language of mankind" — H. W. Longfellow`,
	`"The only truth is music" — Jack Kerouac`,
	`"After silence, that which comes nearest to expressing the inexpressible is music" — Aldous Huxley`,
	`"Music gives a soul to the universe, wings to the mind" — Plato`,
	`"If music be the food of love, play on" — Shakespeare`,
	`"Everything in the universe has rhythm" — unknown`,
	`"Let the music play" — unknown`,
	`"When in doubt, turn up the volume" — unknown`,
	`"Music is what feelings sound like" — unknown`,
}

const quoteRotateEvery = 60

var idleTips = []string{
	"Press `?` for all keyboard shortcuts",
	"`Tab` cycles focus · `o` opens the download folder",
	"Press `R` for fresh recommendations",
	"`D` then `Enter` clears the entire queue",
	"`1`-`5` switch between Stream · Favs · Library · History · Settings",
	"`↑↓` or `j`/`k` to navigate · `g`/`G` jump to top/bottom",
	"`space` toggles play / pause",
	"`ctrl+↑` / `ctrl+↓` to reorder the queue",
	"`s` toggles shuffle · `r` cycles repeat",
	"Stream mode plays without downloading — toggle in Settings",
	"Press `x` on any track to download it for offline use",
	"Already have MP3s? Point Download Dir at them in Settings",
	"Media keys work too — ytmgo speaks MPRIS on Linux",
}

const idleTipRotateEvery = 16

func (m Model) currentTip() string {
	tip := idleTips[m.tipIndex%len(idleTips)]
	return tip
}

func (m *Model) advanceTip() {
	m.tipIndex++
	if m.tipIndex >= len(idleTips) {
		m.tipIndex = 0
	}
	m.tickCount = 0
}

func (m Model) Shutdown() {
	if m.player != nil {
		m.player.Shutdown()
	}
	if m.downloader != nil {
		m.downloader.Close()
	}
	discordrpc.Close()
	m.mpris.Close()
	m.viz.Close()
	if m.db != nil {
		m.db.Close()
	}
}
