package search

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"ytmgo/internal/spotify"
	"ytmgo/internal/ytmusic"
)

type PlaylistRef struct {
	Source string
	ID     string
}

var (
	ytListRe = regexp.MustCompile(`(?i)\b(?:music\.|www\.|m\.)?youtube\.com/\S*?[?&]list=([A-Za-z0-9_-]+)`)
	spotRe   = regexp.MustCompile(`(?i)(?:open\.spotify\.com/(?:intl-[a-z-]+/)?playlist/|spotify:playlist:)([A-Za-z0-9]+)`)
)

func ParsePlaylist(s string) (PlaylistRef, bool) {
	s = strings.TrimSpace(s)
	if m := spotRe.FindStringSubmatch(s); m != nil {
		return PlaylistRef{Source: "spotify", ID: m[1]}, true
	}
	if m := ytListRe.FindStringSubmatch(s); m != nil {
		return PlaylistRef{Source: "youtube", ID: m[1]}, true
	}
	return PlaylistRef{}, false
}

const matchTolerance = 5

const resolveWorkers = 6

func PlaylistTracks(ref PlaylistRef) (title string, results []Result, missed int, err error) {
	switch ref.Source {
	case "youtube":
		p, err := ytmusic.PlaylistTracks(ref.ID)
		if err != nil {
			return "", nil, 0, fmt.Errorf("youtube playlist failed: %w", err)
		}
		t := p.Title
		if t == "" {
			t = "Playlist"
		}
		return t, ytTracksToResults(p.Tracks), 0, nil

	case "spotify":
		p, err := spotify.PlaylistTracks(ref.ID)
		if err != nil {
			return "", nil, 0, err
		}
		found := resolveSpotify(p.Tracks)
		results = make([]Result, 0, len(found))
		for _, r := range found {
			if r.ID != "" {
				results = append(results, r)
			}
		}
		t := p.Title
		if t == "" {
			t = "Playlist"
		}
		return t, results, len(p.Tracks) - len(results), nil
	}
	return "", nil, 0, fmt.Errorf("unknown playlist source %q", ref.Source)
}

func resolveSpotify(tracks []spotify.Track) []Result {
	out := make([]Result, len(tracks))
	sem := make(chan struct{}, resolveWorkers)
	var wg sync.WaitGroup
	for i, t := range tracks {
		wg.Add(1)
		go func(i int, t spotify.Track) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cands, err := ytmusic.Search(t.Title+" "+t.Artist, 5)
			if err != nil || len(cands) == 0 {
				return
			}
			out[i] = ytTrackToResult(bestMatch(cands, t.DurationSec))
		}(i, t)
	}
	wg.Wait()
	return out
}

func bestMatch(cands []ytmusic.Track, wantSec int) ytmusic.Track {
	if wantSec <= 0 {
		return cands[0]
	}
	best, bestDiff := cands[0], 1<<30
	for _, c := range cands {
		if c.Duration <= 0 {
			continue
		}
		diff := c.Duration - wantSec
		if diff < 0 {
			diff = -diff
		}
		if diff <= matchTolerance {
			return c
		}
		if diff < bestDiff {
			best, bestDiff = c, diff
		}
	}
	return best
}
