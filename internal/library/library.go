package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ytmgo/internal/deps"
	"ytmgo/internal/proc"
	"ytmgo/internal/queue"
)

type Track = queue.Track

type CacheEntry struct {
	Mtime       int64
	DurationSec int
	Title       string
	Artist      string
	Album       string
}

type DurationCache map[string]CacheEntry

var audioExts = map[string]bool{
	".mp3": true, ".m4a": true, ".flac": true, ".ogg": true, ".opus": true, ".wav": true,
}

func Scan(downloads string, extra []string, cache DurationCache) ([]Track, DurationCache, error) {
	var tracks []Track
	updates := DurationCache{}
	seen := map[string]bool{}

	roots := append([]string{downloads}, extra...)
	for i, root := range roots {
		if root == "" {
			continue
		}
		isDownloads := i == 0
		err := filepath.WalkDir(root, func(fpath string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !audioExts[strings.ToLower(filepath.Ext(d.Name()))] {
				return nil
			}
			if seen[fpath] {
				return nil
			}
			seen[fpath] = true

			var mtime int64
			if info, err := d.Info(); err == nil {
				mtime = info.ModTime().Unix()
			}
			ce, ok := cache[fpath]
			if !ok || ce.Mtime != mtime {
				var ran bool
				ce, ran = probe(fpath)
				ce.Mtime = mtime
				if ran {
					updates[fpath] = ce
				}
			}

			title, artist, album := ce.Title, ce.Artist, ce.Album
			if title == "" {
				if isDownloads {
					title, artist = parseFilename(d.Name())
				} else {
					title = strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
					artist = ""
				}
			}

			tracks = append(tracks, Track{
				ID:          fpath,
				Title:       title,
				Artist:      artist,
				Album:       album,
				Duration:    formatDuration(ce.DurationSec),
				DurationSec: ce.DurationSec,
				FilePath:    fpath,
				Downloaded:  true,
			})
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("reading library dir %s: %w", root, err)
		}
	}
	if tracks == nil {
		tracks = []Track{}
	}
	return tracks, updates, nil
}

func probe(path string) (ce CacheEntry, ran bool) {
	cmd := proc.CommandContext(context.Background(), deps.Path("ffprobe"),
		"-v", "quiet",
		"-print_format", "json",
		"-show_entries", "format=duration:format_tags=title,artist,album:stream_tags=title,artist,album",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		return CacheEntry{}, errors.As(err, &exit)
	}
	var result struct {
		Format struct {
			Duration string            `json:"duration"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Tags map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return CacheEntry{}, true
	}

	if result.Format.Duration != "" {
		var secs float64
		if _, err := fmt.Sscanf(result.Format.Duration, "%f", &secs); err == nil {
			ce.DurationSec = int(secs)
		}
	}
	tagSets := [][]map[string]string{{result.Format.Tags}}
	for _, s := range result.Streams {
		tagSets = append(tagSets, []map[string]string{s.Tags})
	}
	for _, set := range tagSets {
		for _, tags := range set {
			if ce.Title == "" {
				ce.Title = tagValue(tags, "title")
			}
			if ce.Artist == "" {
				ce.Artist = tagValue(tags, "artist")
			}
			if ce.Album == "" {
				ce.Album = tagValue(tags, "album")
			}
		}
	}
	return ce, true
}

func tagValue(tags map[string]string, key string) string {
	for k, v := range tags {
		if strings.EqualFold(k, key) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseFilename(name string) (title, artist string) {
	stem := strings.TrimSuffix(name, filepath.Ext(name))

	if idx := strings.Index(stem, " - "); idx > 0 {
		artist = strings.TrimSpace(stem[:idx])
		title = strings.TrimSpace(stem[idx+3:])
		title = cleanTitle(title)
		return title, artist
	}

	title = cleanTitle(stem)
	return title, ""
}

func cleanTitle(t string) string {
	suffixes := []string{
		"(Official Music Video)",
		"(Official Video)",
		"(Official Lyric Video)",
		"(Lyric Video)",
		"(Lyrics)",
		"(Audio)",
		"(Official Audio)",
		"[Official Music Video]",
		"[Official Video]",
		"[Lyrics]",
		"|",
	}
	for _, s := range suffixes {
		if idx := strings.Index(t, s); idx >= 0 {
			t = strings.TrimSpace(t[:idx])
		}
	}
	return t
}

func formatDuration(secs int) string {
	if secs <= 0 {
		return "0:00"
	}
	m := secs / 60
	s := secs % 60
	return fmt.Sprintf("%d:%02d", m, s)
}
