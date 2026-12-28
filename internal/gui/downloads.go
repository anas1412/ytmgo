package gui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"ytmgo/internal/deps"
	"ytmgo/internal/downloader"
	"ytmgo/internal/library"
	"ytmgo/internal/proc"
	"ytmgo/internal/queue"
	"ytmgo/internal/settings"
	"ytmgo/internal/ytmusic"
)

type Host struct {
	Emit       func(event string, data any)
	PickFolder func(title string) (string, error)
	Quit       func()
}

func Attach(a *App, h Host) {
	a.host = h
	if a.scanLibrary != nil {
		go a.Rescan()
	}
}

func Close(a *App) {
	if a.quit != nil {
		a.quit()
	}
	if a.discord != nil {
		a.discord.close()
	}
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	if a.dl != nil {
		a.dl.Close()
	}
}

func (a *App) emit(event string, data any) {
	if a.host.Emit != nil {
		a.host.Emit(event, data)
	}
}

type downloads interface {
	HasPendingJob(trackID string) bool
	IsDownloaded(trackID, title, uploader, outDir string) bool
	Enqueue(trackID, title, uploader, url, outDir, coverURL string)
	EnqueueAs(trackID, title, uploader, url, outDir, coverURL, nameStem string)
	SetFormat(format string)
	Jobs() []*downloader.Job
	Progress() <-chan downloader.ProgressEvent
	Close()
}

func (a *App) startDownloads() downloads {
	if a.dl == nil {
		a.mu.Lock()
		format := a.settings.DownloadFormat
		a.mu.Unlock()
		a.dl = a.newDownloader(a.downloadDir(), format)
		go a.watch(a.dl)
	}
	return a.dl
}

func (a *App) downloadDir() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.ResolveDownloadDir()
}

func (a *App) watch(dl downloads) {
	for ev := range dl.Progress() {
		if ev.Status == downloader.StatusDone || ev.Status == downloader.StatusSkipped {
			a.mu.Lock()
			queued := false
			for _, t := range a.q.Tracks() {
				queued = queued || t.ID == ev.TrackID
			}
			var s QueueState
			if queued {
				a.q.UpdateTrack(ev.TrackID, func(t *queue.Track) {
					t.Downloaded = true
					if ev.FilePath != "" {
						t.FilePath = ev.FilePath
					}
				})
				s = a.changed()
			}
			a.added(queue.Track{ID: ev.FilePath, Title: ev.Title, Artist: ev.Uploader, FilePath: ev.FilePath, Downloaded: true})
			lib := a.lib
			a.mu.Unlock()
			if queued {
				a.emit("queue", s)
			}
			if lib != nil {
				a.emit("library", lib)
			}
		}
		a.emit("downloads", jobList(dl))
	}
}

type DownloadJob struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Artist   string   `json:"artist"`
	Status   string   `json:"status"`
	Progress float64  `json:"progress"`
	Problem  *Problem `json:"problem"`
}

var statusNames = map[downloader.Status]string{
	downloader.StatusPending:     "pending",
	downloader.StatusDownloading: "downloading",
	downloader.StatusDone:        "done",
	downloader.StatusFailed:      "failed",
	downloader.StatusSkipped:     "done",
}

func (a *App) Downloads() []DownloadJob {
	a.dlMu.Lock()
	dl := a.dl
	a.dlMu.Unlock()
	if dl == nil {
		return []DownloadJob{}
	}
	return jobList(dl)
}

func jobList(dl downloads) []DownloadJob {
	out := []DownloadJob{}
	for _, j := range dl.Jobs() {
		d := DownloadJob{ID: j.TrackID, Title: j.Title, Artist: j.Uploader, Status: statusNames[j.Status], Progress: j.Progress}
		if j.Err != nil {
			d.Problem = problem(j.Err).(*Problem)
		}
		out = append(out, d)
	}
	return out
}

const (
	Queued        = "queued"
	AlreadyQueued = "pending"
	AlreadyThere  = "downloaded"
)

type ToolFetch struct {
	Name  string `json:"name"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

func (a *App) needFFmpeg() error {
	if a.fetchTool == nil {
		return nil
	}
	a.toolMu.Lock()
	defer a.toolMu.Unlock()
	last := int64(-1)
	return problem(a.fetchTool("ffmpeg", func(done, total int64) {
		if pct := done * 100 / max(total, 1); total <= 0 || pct != last {
			last = pct
			a.emit("tool", ToolFetch{Name: "ffmpeg", Done: done, Total: total})
		}
	}))
}

func (a *App) Download(t queue.Track) (string, error) {
	if err := a.needFFmpeg(); err != nil {
		return "", err
	}
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	dl, dir := a.startDownloads(), a.downloadDir()
	switch {
	case dl.HasPendingJob(t.ID):
		return AlreadyQueued, nil
	case dl.IsDownloaded(t.ID, t.Title, t.Artist, dir):
		return AlreadyThere, nil
	}
	dl.Enqueue(t.ID, t.Title, t.Artist, t.URL, dir, t.CoverURL)
	a.emit("downloads", jobList(dl))
	return Queued, nil
}

func (a *App) DownloadAlbum(browseID string) (int, error) {
	if browseID == "" {
		return 0, problem(errNoAlbum)
	}
	full, err := a.album(browseID)
	if err != nil {
		return 0, problem(err)
	}
	if err := a.needFFmpeg(); err != nil {
		return 0, err
	}
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	dl := a.startDownloads()
	dir := downloader.AlbumDir(a.downloadDir(), full.Artist, full.Title)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, problem(err)
	}
	for i, t := range full.Tracks {
		stem := downloader.AlbumStem(i+1, len(full.Tracks), t.Title)
		dl.EnqueueAs(t.VideoID, t.Title, full.Artist, ytmusic.WatchURL(t.VideoID), dir, t.CoverURL, stem)
	}
	a.emit("downloads", jobList(dl))
	return len(full.Tracks), nil
}

func (a *App) OpenDownloads() error {
	dir := a.downloadDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return problem(err)
	}
	return problem(a.open(dir))
}

func (a *App) SetDownloadFormat(f string) string {
	if f != settings.FormatMP3 {
		f = settings.FormatM4A
	}
	a.mu.Lock()
	a.settings.DownloadFormat = f
	a.saveSettings(a.settings)
	a.mu.Unlock()
	a.dlMu.Lock()
	if a.dl != nil {
		a.dl.SetFormat(f)
	}
	a.dlMu.Unlock()
	return f
}

func (a *App) ChooseDownloadFolder() (string, error) {
	if a.host.PickFolder == nil {
		return a.downloadDir(), nil
	}
	dir, err := a.host.PickFolder("Download folder")
	if err != nil {
		return a.downloadDir(), problem(err)
	}
	if dir != "" {
		a.mu.Lock()
		a.settings.DownloadDir = dir
		a.saveSettings(a.settings)
		a.mu.Unlock()
		go a.Rescan()
	}
	return a.downloadDir(), nil
}

func (a *App) PlaySource(t queue.Track) (string, error) {
	if path := a.fileOf(t); path != "" {
		return a.serve(t.ID, path), nil
	}
	a.mu.Lock()
	mode := a.settings.PlaybackMode
	a.mu.Unlock()
	switch mode {
	case settings.PlaybackHybrid:
		go a.Download(t)
	case settings.PlaybackOffline:
		path, err := a.downloadFirst(t)
		if err != nil {
			return "", err
		}
		if path != "" {
			return a.serve(t.ID, path), nil
		}
	}
	if t.URL == "" {
		return "", problem(errNoSource)
	}
	src, err := a.streamURL(t.URL)
	return src, problem(err)
}

func (a *App) fileOf(t queue.Track) string {
	a.mu.Lock()
	path := ""
	for _, have := range append(a.q.Tracks(), t) {
		if have.ID == t.ID && have.Downloaded && have.FilePath != "" {
			path = have.FilePath
			break
		}
	}
	if f, ok := library.Match(a.lib, t); path == "" && ok {
		path = f.FilePath
	}
	a.mu.Unlock()
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func (a *App) serve(id, path string) string {
	a.localMu.Lock()
	defer a.localMu.Unlock()
	if a.local == nil {
		a.local = map[string]string{}
	}
	a.local[id] = path
	return a.mediaBase + "/local/" + url.PathEscape(id)
}

func (a *App) downloadFirst(t queue.Track) (string, error) {
	if did, err := a.Download(t); err != nil || did == AlreadyThere {
		return "", err
	}
	a.dlMu.Lock()
	dl := a.dl
	a.dlMu.Unlock()
	for {
		jobs := dl.Jobs()
		for _, j := range slices.Backward(jobs) {
			if j.TrackID != t.ID {
				continue
			}
			switch j.Status {
			case downloader.StatusDone, downloader.StatusSkipped:
				return j.FilePath, nil
			case downloader.StatusFailed:
				return "", problem(j.Err)
			}
			break
		}
		time.Sleep(a.pollEvery)
	}
}

var errNoSource = errors.New("this track has no link to play it from")

func Media(a *App) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/", func(w http.ResponseWriter, r *http.Request) {
		a.localMu.Lock()
		path := a.local[strings.TrimPrefix(r.URL.Path, "/local/")]
		a.localMu.Unlock()
		if path == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("/art", func(w http.ResponseWriter, r *http.Request) {
		img := a.embeddedArt(r.URL.Query().Get("p"))
		if img == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(img))
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(img)
	})
	return mux
}

func ServeMedia(a *App) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := make([]byte, 16)
	rand.Read(secret)
	prefix := "/" + hex.EncodeToString(secret)
	a.mediaBase = "http://" + ln.Addr().String() + prefix
	go http.Serve(ln, http.StripPrefix(prefix, Media(a)))
	return nil
}

func (a *App) MediaBase() string { return a.mediaBase }

func (a *App) embeddedArt(path string) []byte {
	a.mu.Lock()
	known := slices.ContainsFunc(a.lib, func(t queue.Track) bool { return t.FilePath == path })
	a.mu.Unlock()
	if path == "" || !known {
		return nil
	}
	a.localMu.Lock()
	img, ok := a.art[path]
	a.localMu.Unlock()
	if ok {
		return img
	}
	out, err := proc.CommandContext(context.Background(), deps.Path("ffmpeg"),
		"-v", "quiet", "-i", path, "-an", "-frames:v", "1",
		"-vf", "scale='min(544,iw)':-2", "-c:v", "mjpeg", "-q:v", "3", "-f", "image2pipe", "-").Output()
	if err != nil || len(out) == 0 {
		out = nil
	}
	a.localMu.Lock()
	if a.art == nil {
		a.art = map[string][]byte{}
	}
	a.art[path] = out
	a.localMu.Unlock()
	return out
}
