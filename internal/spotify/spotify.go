package spotify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

type Track struct {
	Title       string
	Artist      string
	DurationSec int
}

type Playlist struct {
	ID     string
	Title  string
	Tracks []Track
}

var nextDataRe = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

type embedPayload struct {
	Props struct {
		PageProps struct {
			State struct {
				Data struct {
					Entity struct {
						Name      string `json:"name"`
						TrackList []struct {
							Title    string `json:"title"`
							Subtitle string `json:"subtitle"`
							Duration int    `json:"duration"`
						} `json:"trackList"`
					} `json:"entity"`
				} `json:"data"`
			} `json:"state"`
		} `json:"pageProps"`
	} `json:"props"`
}

func PlaylistTracks(id string) (Playlist, error) {
	p := Playlist{ID: id}

	req, err := http.NewRequest("GET", "https://open.spotify.com/embed/playlist/"+id, nil)
	if err != nil {
		return p, fmt.Errorf("spotify: request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")

	resp, err := httpClient.Do(req)
	if err != nil {
		return p, fmt.Errorf("spotify: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return p, fmt.Errorf("spotify: HTTP %d (is the playlist public?)", resp.StatusCode)
	}

	body := make([]byte, 0, 128<<10)
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		body = append(body, buf[:n]...)
		if err != nil || len(body) > 8<<20 {
			break
		}
	}

	m := nextDataRe.FindSubmatch(body)
	if m == nil {
		return p, fmt.Errorf("spotify: no playlist data in the page (the embed format changed?)")
	}
	var payload embedPayload
	if err := json.Unmarshal(m[1], &payload); err != nil {
		return p, fmt.Errorf("spotify: decode: %w", err)
	}

	e := payload.Props.PageProps.State.Data.Entity
	p.Title = e.Name
	for _, t := range e.TrackList {
		if t.Title == "" {
			continue
		}
		p.Tracks = append(p.Tracks, Track{
			Title:       tidy(t.Title),
			Artist:      tidy(t.Subtitle),
			DurationSec: t.Duration / 1000,
		})
	}
	if len(p.Tracks) == 0 {
		return p, fmt.Errorf("spotify: playlist has no tracks (private or empty?)")
	}
	return p, nil
}

func tidy(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}
