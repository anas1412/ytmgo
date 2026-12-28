package gui

import "ytmgo/internal/db"

const recentShown = 7

func (a *App) PlayedFrom(s db.Source) {
	if a.recordSource != nil {
		a.recordSource(s)
	}
}

func (a *App) Recent() []db.Source {
	if a.sources == nil {
		return []db.Source{}
	}
	s, err := a.sources(recentShown)
	if err != nil || s == nil {
		return []db.Source{}
	}
	return s
}
