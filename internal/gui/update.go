package gui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"ytmgo/internal/proc"
	"ytmgo/internal/update"
	"ytmgo/internal/version"
)

type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
}

func (a *App) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{Current: version.Version}
	if version.Version == "dev" {
		return info, nil
	}
	latest, err := a.latest()
	if err != nil {
		return info, problem(err)
	}
	info.Latest, info.Available = latest, update.Newer(version.Version, latest)
	return info, nil
}

func (a *App) InstallUpdate() error {
	if runtime.GOOS != "windows" {
		return problem(errNoInstaller)
	}
	tag, err := a.latest()
	if err != nil {
		return problem(err)
	}
	shown := -1
	path, err := a.fetchInstaller(tag, filepath.Join(os.TempDir(), "ytmgo-update"), func(f float64) {
		if p := int(f * 100); p != shown {
			shown = p
			a.emit("update", p)
		}
	})
	if err != nil {
		return problem(err)
	}
	exe, err := os.Executable()
	if err != nil {
		return problem(err)
	}
	if err := proc.Hand(path, "/S", "/D="+filepath.Dir(exe)); err != nil {
		return problem(err)
	}
	if a.host.Quit != nil {
		a.host.Quit()
	}
	return nil
}

var errNoInstaller = errors.New("updates install themselves on Windows only")
