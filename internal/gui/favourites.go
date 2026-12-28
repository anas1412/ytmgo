package gui

import "ytmgo/internal/queue"

func (a *App) Favourites() []queue.Track {
	a.mu.Lock()
	favs := append([]queue.Track{}, a.favs...)
	a.mu.Unlock()
	return a.mark(favs)
}

func (a *App) ToggleFavourite(t queue.Track) []queue.Track {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, have := range a.favs {
		if have.ID == t.ID {
			a.favs = append(a.favs[:i:i], a.favs[i+1:]...)
			a.saveFavs(a.favs)
			return append([]queue.Track{}, a.favs...)
		}
	}
	a.favs = append([]queue.Track{t}, a.favs...)
	a.saveFavs(a.favs)
	return append([]queue.Track{}, a.favs...)
}
