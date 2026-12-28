package deps

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"ytmgo/internal/settings"
)

var (
	mu       sync.Mutex
	resolved = map[string]string{}
)

func Path(name string) string {
	mu.Lock()
	defer mu.Unlock()
	if p, ok := resolved[name]; ok {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	p := resolve(name, exe, BinDir())
	resolved[name] = p
	return p
}

func Bundled(name string) bool {
	p := Path(name)
	return filepath.IsAbs(p) && p != lookPath(name)
}

func BinDir() string {
	base, err := settings.UserDataDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "ytmgo", "bin")
}

func resolve(name, exe, binDir string) string {
	var dirs []string
	if exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dirs = append(dirs, filepath.Dir(exe))
	}
	if binDir != "" {
		dirs = append(dirs, binDir)
	}
	for _, dir := range dirs {
		if candidate := filepath.Join(dir, fileName(name)); isExecutable(candidate) {
			return candidate
		}
	}
	if p := lookPath(name); p != "" {
		return p
	}
	return name
}

func fileName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func lookPath(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

func isExecutable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || fi.Mode().Perm()&0111 != 0
}
