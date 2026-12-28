package visualizer

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Frame []int

type Visualizer struct {
	cmd     *exec.Cmd
	frames  chan Frame
	cfgPath string
	stderr  *bytes.Buffer
	waited  chan struct{}

	mu      sync.Mutex
	latest  Frame
	closed  bool
	exitErr error
}

func Available() bool {
	_, err := exec.LookPath("cava")
	return err == nil
}

func Start(bars int) (*Visualizer, error) {
	if !Available() {
		return nil, fmt.Errorf("cava is not installed")
	}
	if bars < 4 {
		bars = 4
	}
	if bars > 512 {
		bars = 512
	}
	bars -= bars % 2

	cfg, err := writeConfig(bars)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("cava", "-p", cfg)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		os.Remove(cfg)
		return nil, fmt.Errorf("cava stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		os.Remove(cfg)
		return nil, fmt.Errorf("cava start: %w", err)
	}

	v := &Visualizer{cmd: cmd, cfgPath: cfg, frames: make(chan Frame, 2), stderr: &errBuf, waited: make(chan struct{})}
	go v.read(stdout)
	go func() {
		defer close(v.waited)
		err := cmd.Wait()
		v.mu.Lock()
		if !v.closed {
			msg := strings.TrimSpace(errBuf.String())
			switch {
			case msg != "":
				v.exitErr = fmt.Errorf("cava exited: %s", firstLine(msg))
			case err != nil:
				v.exitErr = fmt.Errorf("cava exited: %w", err)
			default:
				v.exitErr = fmt.Errorf("cava exited unexpectedly")
			}
		}
		v.mu.Unlock()
	}()
	return v, nil
}

func (v *Visualizer) Err() error {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.exitErr
}

func firstLine(s string) string {
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}
	return s
}

func (v *Visualizer) Frames() <-chan Frame { return v.frames }

func (v *Visualizer) Latest() Frame {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.latest
}

func (v *Visualizer) Close() {
	if v == nil {
		return
	}
	v.mu.Lock()
	if v.closed {
		v.mu.Unlock()
		return
	}
	v.closed = true
	v.mu.Unlock()

	if v.cmd != nil && v.cmd.Process != nil {
		v.cmd.Process.Kill()
		select {
		case <-v.waited:
		case <-time.After(2 * time.Second):
		}
	}
	if v.cfgPath != "" {
		os.Remove(v.cfgPath)
	}
}

func (v *Visualizer) read(stdout interface{ Read([]byte) (int, error) }) {
	defer close(v.frames)
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		fields := strings.Split(strings.TrimSuffix(scanner.Text(), ";"), ";")
		frame := make(Frame, 0, len(fields))
		for _, f := range fields {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil {
				continue
			}
			frame = append(frame, n)
		}
		if len(frame) == 0 {
			continue
		}
		v.mu.Lock()
		v.latest = frame
		v.mu.Unlock()
		select {
		case v.frames <- frame:
		default:
		}
	}
}

func writeConfig(bars int) (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, fmt.Sprintf("ytmgo-cava-%d.conf", os.Getpid()))
	body := fmt.Sprintf(`[general]
framerate = 20
bars = %d
autosens = 1

[output]
method = raw
raw_target = /dev/stdout
data_format = ascii
ascii_max_range = 100
bar_delimiter = 59
frame_delimiter = 10

[smoothing]
noise_reduction = 30
`, bars)
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		return "", fmt.Errorf("cava config: %w", err)
	}
	return path, nil
}

func InstallHint() string {
	for _, pm := range []struct{ bin, cmd string }{
		{"pacman", "sudo pacman -S cava"},
		{"apt", "sudo apt install cava"},
		{"dnf", "sudo dnf install cava"},
		{"zypper", "sudo zypper install cava"},
		{"apk", "sudo apk add cava"},
		{"brew", "brew install cava"},
	} {
		if _, err := exec.LookPath(pm.bin); err == nil {
			return pm.cmd
		}
	}
	return "install cava with your package manager"
}
