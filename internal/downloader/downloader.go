package downloader

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"ytmgo/internal/deps"
	"ytmgo/internal/proc"
	"ytmgo/internal/ytresolve"
)

var coverClient = &http.Client{Timeout: 30 * time.Second}

type Status int

const (
	StatusPending Status = iota
	StatusDownloading
	StatusDone
	StatusFailed
	StatusSkipped
)

type Job struct {
	TrackID  string
	Title    string
	Uploader string
	URL      string
	OutDir   string
	CoverURL string
	NameStem string
	Status   Status
	Progress float64
	FilePath string
	Err      error
}

type ProgressEvent struct {
	TrackID  string
	Title    string
	Uploader string
	Progress float64
	Status   Status
	FilePath string
	Err      error
}

type Downloader struct {
	mu       sync.Mutex
	jobs     []*Job
	jobCh    chan *Job
	progress chan ProgressEvent
	ctx      context.Context
	cancel   context.CancelFunc
	format   string
	wg       sync.WaitGroup
}

func New(outDir, format string) *Downloader {
	if format == "" {
		format = "m4a"
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &Downloader{
		jobCh:    make(chan *Job, 100),
		progress: make(chan ProgressEvent, 200),
		ctx:      ctx,
		cancel:   cancel,
		format:   format,
	}
	d.wg.Add(1)
	go d.worker(outDir)
	return d
}

func (d *Downloader) SetFormat(format string) {
	if format != "" {
		d.mu.Lock()
		d.format = format
		d.mu.Unlock()
	}
}

func (d *Downloader) Progress() <-chan ProgressEvent {
	return d.progress
}

func (d *Downloader) Enqueue(trackID, title, uploader, url, outDir, coverURL string) {
	d.EnqueueAs(trackID, title, uploader, url, outDir, coverURL, "")
}

func (d *Downloader) EnqueueAs(trackID, title, uploader, url, outDir, coverURL, nameStem string) {
	ext := "." + d.currentFormat()
	expected := filepath.Join(outDir, stemFor(uploader, title, nameStem)+ext)
	if _, err := os.Stat(expected); err == nil {
		d.send(ProgressEvent{
			TrackID:  trackID,
			Title:    title,
			Uploader: uploader,
			Progress: 100,
			Status:   StatusSkipped,
			FilePath: expected,
		})
		return
	}
	if fp := findExisting(outDir, trackID); fp != "" {
		d.send(ProgressEvent{
			TrackID:  trackID,
			Title:    title,
			Uploader: uploader,
			Progress: 100,
			Status:   StatusSkipped,
			FilePath: fp,
		})
		return
	}

	job := &Job{
		TrackID:  trackID,
		Title:    title,
		Uploader: uploader,
		URL:      url,
		OutDir:   outDir,
		CoverURL: coverURL,
		NameStem: nameStem,
		Status:   StatusPending,
	}
	d.mu.Lock()
	d.jobs = append(d.jobs, job)
	d.mu.Unlock()
	d.jobCh <- job
}

func (d *Downloader) IsDownloaded(trackID, title, uploader, outDir string) bool {
	return d.IsDownloadedAs(trackID, title, uploader, outDir, "")
}

func (d *Downloader) IsDownloadedAs(trackID, title, uploader, outDir, nameStem string) bool {
	ext := "." + d.currentFormat()
	if nameStem != "" || (uploader != "" && title != "") {
		expected := filepath.Join(outDir, stemFor(uploader, title, nameStem)+ext)
		if _, err := os.Stat(expected); err == nil {
			return true
		}
	}
	if fp := findExisting(outDir, trackID); fp != "" {
		return true
	}
	return false
}

func (d *Downloader) HasPendingJob(trackID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, j := range d.jobs {
		if j.TrackID == trackID && (j.Status == StatusPending || j.Status == StatusDownloading) {
			return true
		}
	}
	return false
}

func (d *Downloader) Jobs() []*Job {
	d.mu.Lock()
	defer d.mu.Unlock()
	cp := make([]*Job, len(d.jobs))
	for i, j := range d.jobs {
		snapshot := *j
		cp[i] = &snapshot
	}
	return cp
}

func (d *Downloader) Close() {
	d.cancel()
	d.wg.Wait()
}

func (d *Downloader) worker(outDir string) {
	defer d.wg.Done()
	for {
		select {
		case <-d.ctx.Done():
			return
		case job := <-d.jobCh:
			d.runJob(job, outDir)
		}
	}
}

func (d *Downloader) send(ev ProgressEvent) {
	select {
	case d.progress <- ev:
	case <-d.ctx.Done():
	}
}

func (d *Downloader) setJobStatus(job *Job, st Status, err error) {
	d.mu.Lock()
	job.Status = st
	job.Err = err
	d.mu.Unlock()
}

func (d *Downloader) setJobProgress(job *Job, pct float64) {
	d.mu.Lock()
	job.Progress = pct
	d.mu.Unlock()
}

func (d *Downloader) finishJob(job *Job, path string) {
	d.mu.Lock()
	job.Status = StatusDone
	job.Progress = 100
	job.FilePath = path
	d.mu.Unlock()
}

func (d *Downloader) currentFormat() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.format
}

func stemFor(uploader, title, nameStem string) string {
	if nameStem != "" {
		return sanitizeFilename(nameStem)
	}
	return sanitizeFilename(uploader + " - " + title)
}

var progressRe = regexp.MustCompile(`\[download\]\s+(\d+\.\d+)%`)

func (d *Downloader) runJob(job *Job, outDir string) {
	d.setJobStatus(job, StatusDownloading, nil)

	format := d.currentFormat()

	if err := os.MkdirAll(outDir, 0755); err != nil {
		d.setJobStatus(job, StatusFailed, fmt.Errorf("create download dir: %w", err))
		d.send(ProgressEvent{TrackID: job.TrackID, Status: StatusFailed, Err: job.Err})
		return
	}

	videoURL := job.URL
	if videoURL == "" {
		result, err := ytresolve.Resolve(job.Uploader, job.Title)
		if err != nil {
			d.setJobStatus(job, StatusFailed, fmt.Errorf("ytresolve: %w", err))
			d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
			return
		}
		videoURL = result.WebpageURL
		if videoURL == "" {
			videoURL = result.URL
		}
	}
	if videoURL == "" {
		d.setJobStatus(job, StatusFailed, fmt.Errorf("no video URL for %s - %s", job.Uploader, job.Title))
		d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
		return
	}

	stem := stemFor(job.Uploader, job.Title, job.NameStem)
	outPattern := filepath.Join(outDir, stem+".%(ext)s")

	args := []string{
		"--newline",
		"-x",
		"--audio-format", format,
		"--audio-quality", "0",
		"--embed-thumbnail",
		"--embed-metadata",
		"--convert-thumbnails", "jpg",
		"--output", outPattern,
		"--no-playlist",
		videoURL,
	}
	if deps.Bundled("ffmpeg") {
		args = append([]string{"--ffmpeg-location", filepath.Dir(deps.Path("ffmpeg"))}, args...)
	}

	cmd := proc.CommandContext(d.ctx, deps.Path("yt-dlp"), args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		d.setJobStatus(job, StatusFailed, fmt.Errorf("yt-dlp stdout pipe: %w", err))
		d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
		return
	}

	if err := cmd.Start(); err != nil {
		d.setJobStatus(job, StatusFailed, fmt.Errorf("yt-dlp start: %w", err))
		d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
		return
	}

	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			if m := progressRe.FindStringSubmatch(line); len(m) > 1 {
				var pct float64
				fmt.Sscanf(m[1], "%f", &pct)
				d.setJobProgress(job, pct)
				d.send(ProgressEvent{
					TrackID:  job.TrackID,
					Title:    job.Title,
					Uploader: job.Uploader,
					Progress: pct,
					Status:   StatusDownloading,
				})
			}
		}
	}()

	if err := cmd.Wait(); err != nil {
		<-progressDone
		d.setJobStatus(job, StatusFailed, fmt.Errorf("yt-dlp failed: %w", err))
		d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
		return
	}
	<-progressDone

	outPath := filepath.Join(outDir, stem+"."+format)
	if _, err := os.Stat(outPath); err != nil {
		outPath = ""
		entries, _ := os.ReadDir(outDir)
		titleBase := stem
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), titleBase) && !e.IsDir() {
				outPath = filepath.Join(outDir, e.Name())
				break
			}
		}
		if outPath == "" {
			d.setJobStatus(job, StatusFailed, fmt.Errorf("yt-dlp completed but no output file found for %s - %s (expected: %s.*)",
				job.Uploader, job.Title, titleBase))
			d.send(ProgressEvent{TrackID: job.TrackID, Title: job.Title, Uploader: job.Uploader, Status: StatusFailed, Err: job.Err})
			return
		}
	}

	if job.CoverURL != "" {
		if err := d.embedCoverArt(outPath, job.CoverURL); err != nil {
			log.Printf("cover art embed failed for %s - %s: %v",
				job.Uploader, job.Title, err)
		}
	}

	d.finishJob(job, outPath)
	d.send(ProgressEvent{
		TrackID:  job.TrackID,
		Title:    job.Title,
		Uploader: job.Uploader,
		Progress: 100,
		Status:   StatusDone,
		FilePath: job.FilePath,
	})
}

func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func findExisting(dir, trackID string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), trackID) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func (d *Downloader) embedCoverArt(audioPath, coverURL string) error {
	resp, err := coverClient.Get(coverURL)
	if err != nil {
		return fmt.Errorf("download cover: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download cover: HTTP %d", resp.StatusCode)
	}

	coverTmp, err := os.CreateTemp("", "ytmgo-cover-*.jpg")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	defer os.Remove(coverTmp.Name())

	if _, err := io.Copy(coverTmp, resp.Body); err != nil {
		coverTmp.Close()
		return fmt.Errorf("write cover: %w", err)
	}
	coverTmp.Close()

	audioTmp, err := os.CreateTemp(filepath.Dir(audioPath), ".ytmgo-embed-*"+filepath.Ext(audioPath))
	if err != nil {
		return fmt.Errorf("create temp audio: %w", err)
	}
	tmpName := audioTmp.Name()
	audioTmp.Close()

	cmd := proc.CommandContext(d.ctx, deps.Path("ffmpeg"),
		"-i", audioPath,
		"-i", coverTmp.Name(),
		"-map", "0:a",
		"-map", "1:v",
		"-c", "copy",
		"-disposition:v:0", "attached_pic",
		"-y",
		tmpName,
	)
	if err := cmd.Run(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("ffmpeg embed: %w", err)
	}

	if err := os.Rename(tmpName, audioPath); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}
