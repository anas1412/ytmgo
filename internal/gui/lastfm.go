package gui

import (
	"errors"
	"strings"
	"time"

	"ytmgo/internal/lastfm"
	"ytmgo/internal/queue"
)

type LastFMState struct {
	Available bool   `json:"available"`
	User      string `json:"user"`
	Waiting   bool   `json:"waiting"`
	AuthURL   string `json:"authURL"`
}

type lastfmAPI struct {
	configured func() bool
	token      func() (string, error)
	session    func(token string) (lastfm.Session, error)
	nowPlaying func(sessionKey string, t lastfm.Track) error
	scrobble   func(sessionKey string, t lastfm.Track, startedAt time.Time) error
}

var realLastFM = lastfmAPI{
	configured: lastfm.Configured,
	token:      lastfm.GetToken,
	session:    lastfm.GetSession,
	nowPlaying: lastfm.NowPlaying,
	scrobble:   lastfm.Scrobble,
}

func (a *App) lfmState() LastFMState {
	s := LastFMState{Available: a.lfm.configured(), User: a.settings.LastFMUser}
	if a.lfmToken != "" {
		s.Waiting = true
		s.AuthURL = lastfm.AuthURL(a.lfmToken)
	}
	return s
}

func (a *App) LastFM() LastFMState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lfmState()
}

func (a *App) ConnectLastFM() (LastFMState, error) {
	a.mu.Lock()
	if !a.lfm.configured() {
		defer a.mu.Unlock()
		return a.lfmState(), nil
	}
	a.mu.Unlock()
	token, err := a.lfm.token()
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		return a.lfmState(), problem(err)
	}
	a.lfmToken = token
	return a.lfmState(), nil
}

func (a *App) CheckLastFM() (LastFMState, error) {
	a.mu.Lock()
	token := a.lfmToken
	a.mu.Unlock()
	if token == "" {
		return a.LastFM(), nil
	}
	sess, err := a.lfm.session(token)
	a.mu.Lock()
	defer a.mu.Unlock()
	if errors.Is(err, lastfm.ErrNotAuthorized) {
		return a.lfmState(), nil
	}
	if err != nil {
		a.lfmToken = ""
		return a.lfmState(), problem(err)
	}
	a.lfmToken = ""
	a.settings.LastFMSessionKey = sess.Key
	a.settings.LastFMUser = sess.User
	a.saveSettings(a.settings)
	return a.lfmState(), nil
}

func (a *App) CancelLastFM() LastFMState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lfmToken = ""
	return a.lfmState()
}

func (a *App) DisconnectLastFM() LastFMState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.LastFMSessionKey = ""
	a.settings.LastFMUser = ""
	a.saveSettings(a.settings)
	return a.lfmState()
}

func (a *App) ScrobbleAfter(duration float64) float64 {
	a.mu.Lock()
	connected := a.settings.LastFMSessionKey != ""
	a.mu.Unlock()
	if after, ok := lastfm.ScrobbleAfter(duration); ok && connected {
		return after
	}
	return -1
}

func (a *App) Scrobble(t queue.Track, startedAt int64) error {
	a.mu.Lock()
	key := a.settings.LastFMSessionKey
	a.mu.Unlock()
	if key == "" {
		return nil
	}
	return problem(a.lfm.scrobble(key, lfmTrack(t), time.Unix(startedAt, 0)))
}

func (a *App) nowPlaying(t queue.Track) {
	a.mu.Lock()
	key := a.settings.LastFMSessionKey
	a.mu.Unlock()
	if key != "" {
		go a.lfm.nowPlaying(key, lfmTrack(t))
	}
}

func lfmTrack(t queue.Track) lastfm.Track {
	album := t.Album
	if strings.HasSuffix(album, " plays") || strings.HasSuffix(album, " views") {
		album = ""
	}
	return lastfm.Track{Artist: t.Artist, Title: t.Title, Album: album, Duration: t.DurationSec}
}
