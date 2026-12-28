package gui

import (
	"errors"

	"ytmgo/internal/db"
	"ytmgo/internal/queue"
)

func (a *App) MyPlaylists() []db.PlaylistInfo {
	if a.pl == nil {
		return []db.PlaylistInfo{}
	}
	list, err := a.pl.list()
	if err != nil || list == nil {
		return []db.PlaylistInfo{}
	}
	return list
}

type MyPlaylistPage struct {
	ID      int64         `json:"id"`
	Name    string        `json:"name"`
	Seconds int           `json:"seconds"`
	Covers  []string      `json:"covers"`
	Tracks  []queue.Track `json:"tracks"`
}

func (a *App) MyPlaylist(id int64) (MyPlaylistPage, error) {
	p, err := a.pl.load(id)
	if err != nil {
		return MyPlaylistPage{}, problem(err)
	}
	v := MyPlaylistPage{ID: p.ID, Name: p.Name, Covers: db.Covers(p.Tracks), Tracks: a.mark(p.Tracks)}
	for _, t := range p.Tracks {
		v.Seconds += t.DurationSec
	}
	return v, nil
}

func (a *App) CreatePlaylist(name string, tracks []queue.Track) (int64, error) {
	id, err := a.pl.create(name, tracks)
	return id, problem(err)
}

func (a *App) AddToPlaylist(id int64, tracks []queue.Track) (int, error) {
	p, err := a.pl.load(id)
	if err != nil {
		return 0, problem(err)
	}
	all, added := db.AppendNew(p.Tracks, tracks)
	if added == 0 {
		return 0, nil
	}
	return added, problem(a.pl.set(id, all))
}

func (a *App) RemoveFromPlaylist(id int64, i int) (MyPlaylistPage, error) {
	return a.editPlaylist(id, func(ts []queue.Track) ([]queue.Track, error) {
		if i < 0 || i >= len(ts) {
			return nil, errNoSuchSong
		}
		return append(ts[:i:i], ts[i+1:]...), nil
	})
}

func (a *App) MovePlaylistTrack(id int64, from, to int) (MyPlaylistPage, error) {
	return a.editPlaylist(id, func(ts []queue.Track) ([]queue.Track, error) {
		if from < 0 || from >= len(ts) || to < 0 || to >= len(ts) {
			return nil, errNoSuchSong
		}
		t := ts[from]
		ts = append(ts[:from:from], ts[from+1:]...)
		return append(ts[:to:to], append([]queue.Track{t}, ts[to:]...)...), nil
	})
}

func (a *App) editPlaylist(id int64, edit func([]queue.Track) ([]queue.Track, error)) (MyPlaylistPage, error) {
	p, err := a.pl.load(id)
	if err != nil {
		return MyPlaylistPage{}, problem(err)
	}
	ts, err := edit(p.Tracks)
	if err != nil {
		return MyPlaylistPage{}, problem(err)
	}
	if err := a.pl.set(id, ts); err != nil {
		return MyPlaylistPage{}, problem(err)
	}
	return a.MyPlaylist(id)
}

func (a *App) RenamePlaylist(id int64, name string) error {
	return problem(a.pl.rename(id, name))
}

func (a *App) DeletePlaylist(id int64) error {
	return problem(a.pl.remove(id))
}

var errNoSuchSong = errors.New("that song is not in the playlist any more")

type playlistStore struct {
	list   func() ([]db.PlaylistInfo, error)
	load   func(id int64) (db.Playlist, error)
	create func(name string, tracks []queue.Track) (int64, error)
	set    func(id int64, tracks []queue.Track) error
	rename func(id int64, name string) error
	remove func(id int64) error
}
