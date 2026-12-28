package discordrpc

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"ytmgo/internal/player"
	"ytmgo/internal/queue"

	"github.com/hugolgst/rich-go/ipc"
)

const clientID = "1512079698518081608"

var (
	mu       sync.Mutex
	loggedIn bool
	shown    string
)

type activityPayload struct {
	Name       string             `json:"name"`
	Type       int                `json:"type"`
	Details    string             `json:"details,omitempty"`
	State      string             `json:"state,omitempty"`
	Assets     *assetsPayload     `json:"assets,omitempty"`
	Timestamps *timestampsPayload `json:"timestamps,omitempty"`
}

type assetsPayload struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
}

type timestampsPayload struct {
	Start uint64 `json:"start,omitempty"`
}

type setActivityFrame struct {
	Cmd   string          `json:"cmd"`
	Args  setActivityArgs `json:"args"`
	Nonce string          `json:"nonce"`
}

type setActivityArgs struct {
	PID      int              `json:"pid"`
	Activity *activityPayload `json:"activity"`
}

func Init() error {
	mu.Lock()
	defer mu.Unlock()
	if loggedIn {
		return nil
	}

	if err := ipc.OpenSocket(); err != nil {
		return fmt.Errorf("discord rpc: open socket: %w", err)
	}

	h := map[string]string{"v": "1", "client_id": clientID}
	hData, _ := json.Marshal(h)
	ipc.Send(0, string(hData))

	loggedIn = true
	return nil
}

func Close() {
	mu.Lock()
	defer mu.Unlock()
	if !loggedIn {
		return
	}
	defer func() { recover() }()
	ipc.CloseSocket()
	loggedIn = false
}

func nonce() string {
	buf := make([]byte, 16)
	rand.Read(buf)
	buf[6] = (buf[6] & 0x0f) | 0x40
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:])
}

func sendActivity(name, details, state, largeImage, largeText string, activityType int, start *time.Time) {
	act := &activityPayload{
		Name:    name,
		Type:    activityType,
		Details: details,
		State:   state,
	}
	if largeImage != "" {
		act.Assets = &assetsPayload{
			LargeImage: largeImage,
			LargeText:  largeText,
		}
	}
	if start != nil {
		act.Timestamps = &timestampsPayload{
			Start: uint64(start.UnixNano() / 1e6),
		}
	}

	frame := setActivityFrame{
		Cmd: "SET_ACTIVITY",
		Args: setActivityArgs{
			PID:      os.Getpid(),
			Activity: act,
		},
		Nonce: nonce(),
	}

	data, err := json.Marshal(frame)
	if err != nil {
		return
	}
	ipc.Send(1, string(data))
}

func ShowIdle() {
	mu.Lock()
	logged := loggedIn
	mu.Unlock()
	if !logged {
		return
	}
	sendActivity("Browsing Music", "", "", "ytmgo-logo", "ytmgo – YT Music from Terminal", 2, nil)
}

func Update(track queue.Track, state player.State, position float64) {
	mu.Lock()
	logged := loggedIn
	mu.Unlock()
	if !logged {
		return
	}

	var start *time.Time
	if state == player.StatePlaying || state == player.StatePaused {
		t := time.Now().Add(-time.Duration(position * float64(time.Second)))
		start = &t
	}

	mu.Lock()
	shown = track.ID
	mu.Unlock()
	if track.CoverURL == "" && track.Title != "" {
		asked := time.Now()
		track.CoverURL, _ = coverFor(track.Artist, track.Title, func(c string) {
			mu.Lock()
			still := shown == track.ID
			mu.Unlock()
			if !still {
				return
			}
			t := track
			t.CoverURL = c
			at := position
			if state == player.StatePlaying {
				at += time.Since(asked).Seconds()
			}
			Update(t, state, at)
		})
	}

	largeImage := "ytmgo-logo"
	if track.CoverURL != "" {
		largeImage = track.CoverURL
	}

	sendActivity(track.Title, track.Title, track.Artist, largeImage, "ytmgo – YT Music from Terminal", 2, start)
}
