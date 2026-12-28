package gui

import (
	"slices"

	"ytmgo/internal/db"
)

func (a *App) Saved(kind string) []db.Saved {
	if a.loadSaved == nil {
		return []db.Saved{}
	}
	s, err := a.loadSaved(kind)
	if err != nil || s == nil {
		return []db.Saved{}
	}
	return s
}

func (a *App) IsSaved(kind, id string) bool {
	return slices.ContainsFunc(a.Saved(kind), func(s db.Saved) bool { return s.ID == id })
}

func (a *App) ToggleSaved(s db.Saved) (bool, error) {
	if a.IsSaved(s.Kind, s.ID) {
		return false, problem(a.unsave(s.Kind, s.ID))
	}
	return true, problem(a.save(s))
}
