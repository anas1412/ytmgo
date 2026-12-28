package gui

import (
	"ytmgo/internal/discordrpc"
	"ytmgo/internal/library"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/ytmusic"
)

func (a *App) ShareLink(t queue.Track) string {
	if !ytmusic.IsVideoID(t.ID) {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return ytmusic.ShareURL(t.ID, a.settings.CopyMusicLinks)
}

func (a *App) SetCopyMusicLinks(music bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.CopyMusicLinks = music
	a.saveSettings(a.settings)
	return music
}

func (a *App) Presence(t *queue.Track, playing bool, position float64) {
	a.mu.Lock()
	on := a.settings.DiscordRPCEnabled
	a.mu.Unlock()
	if !on || a.discord == nil {
		return
	}
	if t != nil && t.CoverURL == "" {
		c := *t
		c.CoverURL = a.publicCover(c)
		t = &c
	}
	a.discord.update(t, playing, position)
}

func (a *App) publicCover(t queue.Track) string {
	key := library.MatchKey(t)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, have := range append(a.q.Tracks(), a.favs...) {
		if have.CoverURL != "" && library.MatchKey(have) == key {
			return have.CoverURL
		}
	}
	return ""
}

func (a *App) SetDiscord(on bool) bool {
	a.mu.Lock()
	a.settings.DiscordRPCEnabled = on
	a.saveSettings(a.settings)
	a.mu.Unlock()
	if !on && a.discord != nil {
		a.discord.close()
	}
	return on
}

type discord struct {
	update func(t *queue.Track, playing bool, position float64)
	close  func()
}

var realDiscord = &discord{
	update: func(t *queue.Track, playing bool, position float64) {
		if discordrpc.Init() != nil {
			return
		}
		if t == nil {
			discordrpc.ShowIdle()
			return
		}
		state := player.StatePaused
		if playing {
			state = player.StatePlaying
		}
		discordrpc.Update(*t, state, position)
	},
	close: discordrpc.Close,
}
