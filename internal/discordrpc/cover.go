package discordrpc

import (
	"strings"
	"sync"

	"ytmgo/internal/ytmusic"
)

var (
	coverMu sync.Mutex
	covers  = map[string]string{}
	asking  = map[string]bool{}

	findCover = func(artist, title string) (string, error) {
		found, err := ytmusic.Search(strings.TrimSpace(artist+" "+title), 1)
		if err != nil || len(found) == 0 {
			return "", err
		}
		return found[0].CoverURL, nil
	}
)

func coverFor(artist, title string, found func(string)) (string, bool) {
	key := strings.ToLower(artist + "|" + title)
	coverMu.Lock()
	defer coverMu.Unlock()
	if c, ok := covers[key]; ok {
		return c, true
	}
	if !asking[key] {
		asking[key] = true
		go func() {
			c, err := findCover(artist, title)
			coverMu.Lock()
			delete(asking, key)
			if err == nil {
				covers[key] = c
			}
			coverMu.Unlock()
			if err == nil && c != "" {
				found(c)
			}
		}()
	}
	return "", false
}
