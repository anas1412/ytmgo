package search

import (
	"fmt"
	"time"

	"ytmgo/internal/queue"
	"ytmgo/internal/ytmusic"
)

type Result struct {
	ID             string
	Title          string
	Uploader       string
	Album          string
	Duration       int
	URL            string
	CoverURL       string
	AlbumBrowseID  string
	ArtistBrowseID string
	Plays          string
}

func (r Result) ToTrack() queue.Track {
	return queue.Track{
		ID:             r.ID,
		Title:          r.Title,
		Artist:         r.Uploader,
		Album:          r.Album,
		Duration:       formatDuration(r.Duration),
		DurationSec:    r.Duration,
		URL:            r.URL,
		CoverURL:       r.CoverURL,
		AlbumBrowseID:  r.AlbumBrowseID,
		ArtistBrowseID: r.ArtistBrowseID,
	}
}

func Search(query string, limit int) ([]Result, error) {
	tracks, err := ytmusic.Search(query, limit)
	if err != nil {
		return nil, fmt.Errorf("youtube music search failed: %w", err)
	}
	return ytTracksToResults(tracks), nil
}

const (
	SeedHistory = 50
	SeedCount   = 4
)

func Seeds(trackIDs []string, max int) []string {
	seen := make(map[string]bool)
	var seeds []string
	for _, id := range trackIDs {
		if seen[id] || !ytmusic.IsVideoID(id) {
			continue
		}
		seen[id] = true
		seeds = append(seeds, id)
		if len(seeds) >= max {
			break
		}
	}
	return seeds
}

func FetchRecommendations(limit int, seedVideoIDs []string) ([]Result, error) {
	seen := make(map[string]bool)
	for _, id := range seedVideoIDs {
		seen[id] = true
	}

	var results []Result
	var lastErr error
	maxSeeds := 2
	for i, seed := range seedVideoIDs {
		if i >= maxSeeds || len(results) >= limit {
			break
		}
		tracks, err := ytmusic.Radio(seed, limit+len(seen))
		if err != nil {
			lastErr = err
			continue
		}
		for _, t := range tracks {
			if seen[t.VideoID] {
				continue
			}
			seen[t.VideoID] = true
			results = append(results, ytTrackToResult(t))
			if len(results) >= limit {
				break
			}
		}
	}

	if len(results) == 0 && len(seedVideoIDs) > 0 && lastErr != nil {
		return nil, fmt.Errorf("youtube music recommendations failed: %w", lastErr)
	}

	return results, nil
}

func ytTrackToResult(t ytmusic.Track) Result {
	return Result{
		ID:             t.VideoID,
		Title:          t.Title,
		Uploader:       t.Artist,
		Album:          t.Album,
		Duration:       t.Duration,
		URL:            ytmusic.WatchURL(t.VideoID),
		CoverURL:       t.CoverURL,
		AlbumBrowseID:  t.AlbumBrowseID,
		ArtistBrowseID: t.ArtistBrowseID,
	}
}

func ytTracksToResults(tracks []ytmusic.Track) []Result {
	results := make([]Result, 0, len(tracks))
	for _, t := range tracks {
		results = append(results, ytTrackToResult(t))
	}
	return results
}

func formatDuration(secs int) string {
	d := time.Duration(secs) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
