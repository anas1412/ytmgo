package gui

import (
	"errors"
	"os"
	"slices"
	"strings"

	"ytmgo/internal/library"
	"ytmgo/internal/queue"
)

func (a *App) Library() ([]queue.Track, error) {
	a.mu.Lock()
	lib := a.lib
	a.mu.Unlock()
	if lib != nil {
		return lib, nil
	}
	return a.Rescan()
}

func (a *App) Rescan() ([]queue.Track, error) {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	a.mu.Lock()
	downloads, extra := a.settings.ResolveDownloadDir(), a.settings.ResolveLibraryDirs()
	a.mu.Unlock()
	lib, err := a.scanLibrary(downloads, extra)
	if err != nil {
		return nil, problem(err)
	}
	a.mu.Lock()
	a.lib = lib
	marked := false
	for _, t := range a.q.Tracks() {
		if t.Downloaded && t.FilePath != "" {
			continue
		}
		if f, ok := library.Match(lib, t); ok {
			a.q.UpdateTrack(t.ID, func(qt *queue.Track) { qt.Downloaded, qt.FilePath = true, f.FilePath })
			marked = true
		}
	}
	var s QueueState
	if marked {
		s = a.changed()
	}
	a.mu.Unlock()
	if marked {
		a.emit("queue", s)
	}
	a.emit("library", lib)
	return lib, nil
}

func (a *App) mark(ts []queue.Track) []queue.Track {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, t := range ts {
		if t.Downloaded {
			continue
		}
		if f, ok := library.Match(a.lib, t); ok {
			ts[i].Downloaded, ts[i].FilePath = true, f.FilePath
		}
	}
	return ts
}

func (a *App) added(t queue.Track) {
	if a.lib == nil || t.FilePath == "" {
		return
	}
	for _, have := range a.lib {
		if have.FilePath == t.FilePath {
			return
		}
	}
	a.lib = append(a.lib, t)
}

func (a *App) DeleteFile(path string) ([]queue.Track, error) {
	a.mu.Lock()
	i := slices.IndexFunc(a.lib, func(t queue.Track) bool { return t.FilePath == path })
	a.mu.Unlock()
	if i < 0 {
		return a.Library()
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, problem(err)
	}
	a.mu.Lock()
	a.lib = slices.DeleteFunc(a.lib, func(t queue.Track) bool { return t.FilePath == path })
	lib := a.lib
	queued := false
	for _, t := range a.q.Tracks() {
		if t.FilePath == path {
			a.q.UpdateTrack(t.ID, func(qt *queue.Track) { qt.Downloaded, qt.FilePath = false, "" })
			queued = true
		}
	}
	var s QueueState
	if queued {
		s = a.changed()
	}
	a.mu.Unlock()
	if queued {
		a.emit("queue", s)
	}
	return lib, nil
}

func (a *App) folders() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string{}, a.settings.ResolveLibraryDirs()...)
}

func (a *App) AddLibraryFolder() ([]string, error) {
	if a.host.PickFolder == nil {
		return a.folders(), nil
	}
	dir, err := a.host.PickFolder("Add a music folder")
	if err != nil {
		return a.folders(), problem(err)
	}
	if dir == "" || slices.Contains(a.folders(), dir) {
		return a.folders(), nil
	}
	a.setFolders(append(a.folders(), dir))
	go a.Rescan()
	return a.folders(), nil
}

func (a *App) RemoveLibraryFolder(dir string) []string {
	a.setFolders(slices.DeleteFunc(a.folders(), func(d string) bool { return d == dir }))
	go a.Rescan()
	return a.folders()
}

func (a *App) setFolders(dirs []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.LibraryDirs = strings.Join(dirs, ", ")
	a.saveSettings(a.settings)
}
