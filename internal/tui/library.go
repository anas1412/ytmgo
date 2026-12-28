package tui

import (
	"fmt"
	"strings"

	"ytmgo/internal/library"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
)

func searchResultToTrack(r search.Result) queue.Track {
	d := r.Duration
	m := d / 60
	s := d % 60
	return queue.Track{
		ID:             r.ID,
		Title:          r.Title,
		Artist:         r.Uploader,
		Album:          r.Album,
		Duration:       fmt.Sprintf("%d:%02d", m, s),
		DurationSec:    d,
		URL:            r.URL,
		CoverURL:       r.CoverURL,
		AlbumBrowseID:  r.AlbumBrowseID,
		ArtistBrowseID: r.ArtistBrowseID,
	}
}

func (m *Model) resolveTrack(r search.Result) queue.Track {
	t := searchResultToTrack(r)
	if lib, ok := library.Match(m.library, t); ok {
		t.Downloaded = true
		t.FilePath = lib.FilePath
	}
	return t
}

func (m *Model) backfillQueueFromLibrary() {
	if m.queue == nil || len(m.library) == 0 {
		return
	}
	for _, t := range m.queue.Tracks() {
		if t.Downloaded && t.FilePath != "" {
			continue
		}
		lib, ok := library.Match(m.library, t)
		if !ok {
			continue
		}
		fp := lib.FilePath
		sig := library.MatchKey(t)
		m.queue.UpdateTrackByMatch(sig, library.MatchKey, func(qt *queue.Track) {
			qt.Downloaded = true
			qt.FilePath = fp
		})
	}
}

func (m Model) filteredLibrary() []queue.Track {
	if m.activePage != PageLibrary {
		return m.library
	}
	q := m.searchInput.Value()
	if q == "" {
		return m.library
	}
	q = strings.ToLower(q)
	var out []queue.Track
	for _, t := range m.library {
		if strings.Contains(strings.ToLower(t.Title), q) || strings.Contains(strings.ToLower(t.Artist), q) {
			out = append(out, t)
		}
	}
	return out
}
