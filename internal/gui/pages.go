package gui

import (
	"errors"
	"strings"

	"ytmgo/internal/library"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
)

type PageTrack struct {
	queue.Track
	Plays string `json:"plays"`
}

func (a *App) pageTracks(results []search.Result) []PageTrack {
	out := make([]PageTrack, len(results))
	for i, r := range results {
		plays := r.Plays
		plays = strings.TrimSuffix(plays, " plays")
		out[i] = PageTrack{Track: a.mark([]queue.Track{r.ToTrack()})[0], Plays: plays}
	}
	return out
}

type AlbumPage struct {
	BrowseID       string      `json:"browseID"`
	Title          string      `json:"title"`
	Artist         string      `json:"artist"`
	ArtistBrowseID string      `json:"artistBrowseID"`
	Year           string      `json:"year"`
	CoverURL       string      `json:"coverURL"`
	Seconds        int         `json:"seconds"`
	Tracks         []PageTrack `json:"tracks"`
}

func (a *App) Album(browseID string) (AlbumPage, error) {
	if browseID == "" {
		return AlbumPage{}, problem(errNoAlbum)
	}
	full, err := a.album(browseID)
	if err != nil {
		return AlbumPage{}, problem(err)
	}
	p := AlbumPage{
		BrowseID: full.BrowseID, Title: full.Title, Artist: full.Artist,
		ArtistBrowseID: full.ArtistBrowseID, Year: full.Year, CoverURL: full.CoverURL,
		Tracks: a.pageTracks(search.AlbumResults(full)),
	}
	for _, t := range full.Tracks {
		p.Seconds += t.Duration
	}
	return p, nil
}

type Release struct {
	BrowseID string `json:"browseID"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Year     string `json:"year"`
	CoverURL string `json:"coverURL"`
}

type ArtistView struct {
	BrowseID    string      `json:"browseID"`
	Name        string      `json:"name"`
	Subscribers string      `json:"subscribers"`
	PhotoURL    string      `json:"photoURL"`
	Audience    string      `json:"audience"`
	About       string      `json:"about"`
	Songs       []PageTrack `json:"songs"`
	Releases    []Release   `json:"releases"`
}

func (a *App) Artist(browseID string) (ArtistView, error) {
	if browseID == "" {
		return ArtistView{}, problem(errNoArtist)
	}
	page, err := a.artist(browseID)
	if err != nil {
		return ArtistView{}, problem(err)
	}
	v := ArtistView{
		BrowseID: page.BrowseID, Name: page.Name, Subscribers: page.Subscribers,
		PhotoURL: page.ThumbURL, Audience: page.Audience, About: page.About, Songs: a.pageTracks(search.ArtistSongs(page)), Releases: []Release{},
	}
	for _, al := range page.Albums {
		v.Releases = append(v.Releases, Release{BrowseID: al.BrowseID, Title: al.Title, Artist: al.Artist, Year: al.Year, CoverURL: al.CoverURL})
	}
	return v, nil
}

func (a *App) ArtistOfAlbum(albumBrowseID string) (ArtistView, error) {
	if albumBrowseID == "" {
		return ArtistView{}, problem(errNoArtist)
	}
	full, err := a.album(albumBrowseID)
	if err != nil {
		return ArtistView{}, problem(err)
	}
	if full.ArtistBrowseID == "" {
		return ArtistView{}, problem(errNoArtist)
	}
	return a.Artist(full.ArtistBrowseID)
}

var (
	errNoAlbum  = errors.New("no album page for this song")
	errNoArtist = errors.New("no artist page for this song")
)

func (a *App) Locate(t queue.Track) (queue.Track, error) {
	if t.ArtistBrowseID != "" && t.AlbumBrowseID != "" {
		return t, nil
	}
	key := library.MatchKey(t)
	a.mu.Lock()
	found, ok := a.located[key]
	a.mu.Unlock()
	if !ok {
		results, err := a.search(strings.TrimSpace(t.Artist+" "+t.Title), 5)
		if err != nil {
			return t, problem(err)
		}
		for i, r := range results {
			if c := r.ToTrack(); i == 0 || library.MatchKey(c) == key {
				found = c
				if library.MatchKey(c) == key {
					break
				}
			}
		}
		a.mu.Lock()
		if a.located == nil {
			a.located = map[string]queue.Track{}
		}
		a.located[key] = found
		a.mu.Unlock()
	}
	if t.ArtistBrowseID == "" {
		t.ArtistBrowseID = found.ArtistBrowseID
	}
	if t.AlbumBrowseID == "" {
		t.AlbumBrowseID, t.Album = found.AlbumBrowseID, found.Album
	}
	return t, nil
}
