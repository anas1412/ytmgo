package gui

import (
	"ytmgo/internal/db"
	"ytmgo/internal/queue"
	"ytmgo/internal/ytmusic"
)

type HistoryEntry struct {
	queue.Track
	PlayedAt string `json:"playedAt"`
}

const historyShown = 100

func (a *App) History() ([]HistoryEntry, error) {
	plays, err := a.plays(historyShown, 0)
	if err != nil {
		return nil, problem(err)
	}
	tracks := make([]queue.Track, len(plays))
	for i, p := range plays {
		tracks[i] = historyTrack(p)
	}
	a.mark(tracks)
	out := make([]HistoryEntry, len(plays))
	for i, p := range plays {
		out[i] = HistoryEntry{Track: tracks[i], PlayedAt: p.PlayedAt}
	}
	return out, nil
}

func historyTrack(p db.PlayHistoryEntry) queue.Track {
	t := queue.Track{ID: p.TrackID, Title: p.Title, Artist: p.Artist, CoverURL: p.CoverURL}
	if ytmusic.IsVideoID(p.TrackID) {
		t.URL = ytmusic.WatchURL(p.TrackID)
	}
	return t
}

func (a *App) ClearHistory() error {
	return problem(a.clearPlays())
}
