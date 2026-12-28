package player

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"ytmgo/internal/deps"
)

type State int

const (
	StateStopped State = iota
	StatePlaying
	StatePaused
)

const (
	obsTimePos  = 1
	obsDuration = 2
	obsPause    = 3
)

type PositionUpdate struct {
	Position float64
	Duration float64
}

type Player struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	cmdDone    chan struct{}
	conn       net.Conn
	socketPath string
	state      State
	volume     int
	duration   float64
	closing    bool
	posCh      chan PositionUpdate
	endCh      chan bool
}

func New() *Player {
	return &Player{
		volume:     80,
		socketPath: socketPath(),
		posCh:      make(chan PositionUpdate, 10),
		endCh:      make(chan bool, 1),
	}
}

func socketPath() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, fmt.Sprintf("ytmgo-mpv-%d.sock", os.Getpid()))
}

func (p *Player) Positions() <-chan PositionUpdate {
	return p.posCh
}

func (p *Player) Ended() <-chan bool {
	return p.endCh
}

func (p *Player) Play(filePath string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.ensureRunning(); err != nil {
		return err
	}

	p.duration = 0
	if err := p.send("loadfile", filePath, "replace"); err != nil {
		return fmt.Errorf("mpv loadfile: %w", err)
	}
	_ = p.send("set_property", "pause", false)
	_ = p.send("set_property", "volume", p.volume)
	p.state = StatePlaying
	return nil
}

func (p *Player) Pause() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.state {
	case StatePlaying:
		if err := p.send("set_property", "pause", true); err != nil {
			return false
		}
		p.state = StatePaused
		return true
	case StatePaused:
		if err := p.send("set_property", "pause", false); err != nil {
			return false
		}
		p.state = StatePlaying
		return true
	}
	return false
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.send("stop")
	p.state = StateStopped
}

func (p *Player) Seek(delta float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.send("seek", delta, "relative")
}

func (p *Player) SetVolume(v int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	p.volume = v
	_ = p.send("set_property", "volume", v)
}

func (p *Player) Volume() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Player) Shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closing = true
	_ = p.send("quit")
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
	if p.cmd != nil && p.cmd.Process != nil {
		cmd, done := p.cmd, p.cmdDone
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				cmd.Process.Kill()
			}
		}
		p.cmd = nil
		p.cmdDone = nil
	}
	p.state = StateStopped
	os.Remove(p.socketPath)
}

func (p *Player) ensureRunning() error {
	if p.conn != nil {
		return nil
	}

	os.Remove(p.socketPath)

	args := []string{
		"--idle=yes",
		"--no-video",
		"--audio-display=no",
		"--ytdl-format=bestaudio/best",
		fmt.Sprintf("--volume=%d", p.volume),
		fmt.Sprintf("--input-ipc-server=%s", p.socketPath),
		"--quiet",
		"--really-quiet",
	}
	if deps.Bundled("yt-dlp") {
		args = append(args, "--script-opts=ytdl_hook-ytdl_path="+deps.Path("yt-dlp"))
	}
	if ao := os.Getenv("YTMGO_MPV_AO"); ao != "" {
		args = append(args, "--ao="+ao)
	}

	cmd := exec.Command(deps.Path("mpv"), args...)
	cmd.SysProcAttr = procAttr()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("mpv failed to start: %w (is mpv installed?)", err)
	}
	p.cmd = cmd
	done := make(chan struct{})
	p.cmdDone = done

	go func() {
		cmd.Wait()
		close(done)
		p.mu.Lock()
		if p.closing || p.cmd != cmd {
			p.mu.Unlock()
			return
		}
		wasActive := p.state != StateStopped
		p.cmd = nil
		if p.conn != nil {
			p.conn.Close()
			p.conn = nil
		}
		p.state = StateStopped
		p.mu.Unlock()
		if wasActive {
			p.emitEnded(false)
		}
	}()

	conn, err := p.dialSocket()
	if err != nil {
		cmd.Process.Kill()
		p.cmd = nil
		p.cmdDone = nil
		return fmt.Errorf("mpv IPC connect: %w", err)
	}
	p.conn = conn

	go p.readLoop(conn)

	_ = p.send("observe_property", obsTimePos, "time-pos")
	_ = p.send("observe_property", obsDuration, "duration")
	_ = p.send("observe_property", obsPause, "pause")
	return nil
}

func (p *Player) dialSocket() (net.Conn, error) {
	var lastErr error
	for range 100 {
		conn, err := net.DialTimeout("unix", p.socketPath, time.Second)
		if err == nil {
			return conn, nil
		}
		lastErr = err
		time.Sleep(50 * time.Millisecond)
	}
	return nil, lastErr
}

func (p *Player) send(args ...any) error {
	if p.conn == nil {
		return fmt.Errorf("mpv not running")
	}
	data, err := json.Marshal(map[string]any{"command": args})
	if err != nil {
		return fmt.Errorf("mpv command marshal: %w", err)
	}
	data = append(data, '\n')
	p.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := p.conn.Write(data); err != nil {
		return fmt.Errorf("mpv command write: %w", err)
	}
	return nil
}

type ipcEvent struct {
	Event  string `json:"event"`
	ID     int    `json:"id"`
	Data   any    `json:"data"`
	Reason string `json:"reason"`
}

func (p *Player) readLoop(conn net.Conn) {
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var ev ipcEvent
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue
		}
		switch ev.Event {
		case "property-change":
			p.handlePropertyChange(ev)
		case "end-file":
			if ev.Reason == "eof" || ev.Reason == "error" {
				p.mu.Lock()
				p.state = StateStopped
				p.mu.Unlock()
				p.emitEnded(ev.Reason == "eof")
			}
		}
	}
}

func (p *Player) handlePropertyChange(ev ipcEvent) {
	switch ev.ID {
	case obsTimePos:
		pos, ok := ev.Data.(float64)
		if !ok {
			return
		}
		p.mu.Lock()
		dur := p.duration
		p.mu.Unlock()
		select {
		case p.posCh <- PositionUpdate{Position: pos, Duration: dur}:
		default:
		}
	case obsDuration:
		if dur, ok := ev.Data.(float64); ok {
			p.mu.Lock()
			p.duration = dur
			p.mu.Unlock()
		}
	case obsPause:
		if paused, ok := ev.Data.(bool); ok {
			p.mu.Lock()
			if p.state != StateStopped {
				if paused {
					p.state = StatePaused
				} else {
					p.state = StatePlaying
				}
			}
			p.mu.Unlock()
		}
	}
}

func (p *Player) emitEnded(natural bool) {
	select {
	case p.endCh <- natural:
	default:
	}
}
