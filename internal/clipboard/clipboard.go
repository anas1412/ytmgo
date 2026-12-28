package clipboard

import (
	"errors"
	"os/exec"
	"strings"
)

var ErrNoTool = errors.New("no clipboard tool found")

var tools = []struct {
	bin  string
	args []string
}{
	{"wl-copy", nil},
	{"xclip", []string{"-selection", "clipboard"}},
	{"xsel", []string{"--clipboard", "--input"}},
}

func Copy(s string) error {
	for _, t := range tools {
		path, err := exec.LookPath(t.bin)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, t.args...)
		cmd.Stdin = strings.NewReader(s)
		if err := cmd.Run(); err != nil {
			return err
		}
		return nil
	}
	return ErrNoTool
}

func InstallHint() string {
	for _, pm := range []struct{ bin, cmd string }{
		{"pacman", "sudo pacman -S wl-clipboard"},
		{"apt", "sudo apt install wl-clipboard"},
		{"dnf", "sudo dnf install wl-clipboard"},
		{"zypper", "sudo zypper install wl-clipboard"},
		{"apk", "sudo apk add wl-clipboard"},
	} {
		if _, err := exec.LookPath(pm.bin); err == nil {
			return pm.cmd + " (or xclip on X11)"
		}
	}
	return "install wl-clipboard, xclip or xsel"
}
