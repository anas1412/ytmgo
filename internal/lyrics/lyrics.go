package lyrics

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"ytmgo/internal/ytmusic"
)

var ErrNotFound = errors.New("lyrics: not found")

type Line struct {
	Time float64
	Text string
}

type Lyrics struct {
	Raw    string
	Lines  []Line
	Synced bool
	Source string
}

func FromText(text string, synced bool) *Lyrics {
	if synced {
		if lines := ParseLRC(text); len(lines) > 0 {
			return &Lyrics{Raw: text, Lines: lines, Synced: true, Source: "cache"}
		}
	}
	return plainFromText(text, "cache")
}

func Fetch(trackID, title, artist string, durationSec int) (*Lyrics, error) {
	t, a := cleanQuery(title, artist)
	if t == "" {
		return nil, ErrNotFound
	}

	l, lrcErr := fetchLRCLIB(t, a, durationSec)
	if lrcErr == nil {
		return l, nil
	}

	if ytmusic.IsVideoID(trackID) {
		text, err := ytmusic.PlainLyrics(trackID)
		if err == nil && text != "" {
			return plainFromText(text, "youtube"), nil
		}
	}

	if errors.Is(lrcErr, ErrNotFound) {
		return nil, ErrNotFound
	}
	return nil, lrcErr
}

const lrclibURL = "https://lrclib.net/api/get"

const userAgent = "ytmgo (https://github.com/anas1412/ytmgo)"

var httpClient = &http.Client{Timeout: 6 * time.Second}

type lrclibResponse struct {
	PlainLyrics  string `json:"plainLyrics"`
	SyncedLyrics string `json:"syncedLyrics"`
	Instrumental bool   `json:"instrumental"`
}

func fetchLRCLIB(title, artist string, durationSec int) (*Lyrics, error) {
	q := url.Values{}
	q.Set("track_name", title)
	q.Set("artist_name", artist)
	if durationSec > 0 {
		q.Set("duration", strconv.Itoa(durationSec))
	}
	req, err := http.NewRequest("GET", lrclibURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lrclib: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("lrclib: rate limited")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("lrclib: HTTP %d", resp.StatusCode)
	}

	var r lrclibResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("lrclib: decode: %w", err)
	}
	if r.Instrumental {
		return nil, ErrNotFound
	}
	if r.SyncedLyrics != "" {
		if lines := ParseLRC(r.SyncedLyrics); len(lines) > 0 {
			return &Lyrics{Raw: r.SyncedLyrics, Lines: lines, Synced: true, Source: "lrclib"}, nil
		}
	}
	if r.PlainLyrics != "" {
		return plainFromText(r.PlainLyrics, "lrclib"), nil
	}
	return nil, ErrNotFound
}

var lrcTimeRe = regexp.MustCompile(`\[(\d{1,3}):(\d{2})(?:[.:](\d{1,3}))?\]`)

func ParseLRC(raw string) []Line {
	var lines []Line
	for ln := range strings.SplitSeq(raw, "\n") {
		ms := lrcTimeRe.FindAllStringSubmatch(ln, -1)
		if len(ms) == 0 {
			continue
		}
		text := strings.TrimSpace(lrcTimeRe.ReplaceAllString(ln, ""))
		for _, m := range ms {
			min, _ := strconv.Atoi(m[1])
			sec, _ := strconv.Atoi(m[2])
			frac := 0.0
			if m[3] != "" {
				if f, err := strconv.ParseFloat("0."+m[3], 64); err == nil {
					frac = f
				}
			}
			lines = append(lines, Line{
				Time: float64(min*60+sec) + frac,
				Text: text,
			})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Time < lines[j].Time })
	return lines
}

func plainFromText(text string, source string) *Lyrics {
	var lines []Line
	for ln := range strings.SplitSeq(text, "\n") {
		lines = append(lines, Line{Text: strings.TrimRight(ln, " \t\r")})
	}
	for len(lines) > 0 && lines[0].Text == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1].Text == "" {
		lines = lines[:len(lines)-1]
	}
	return &Lyrics{Raw: text, Lines: lines, Synced: false, Source: source}
}

var querySuffixes = []string{
	"(official music video)", "(official video)", "(official lyric video)",
	"(lyric video)", "(lyrics)", "(audio)", "(official audio)",
	"(official hd video)", "(official visualizer)", "(hd)",
	"[official music video]", "[official video]", "[lyric video]",
	"[lyrics]", "[official audio]",
}

func cleanQuery(title, artist string) (string, string) {
	t := strings.TrimSpace(title)
	for {
		lt := strings.ToLower(t)
		if len(lt) != len(t) {
			break
		}
		matched := ""
		for _, suf := range querySuffixes {
			if strings.HasSuffix(lt, suf) {
				matched = suf
				break
			}
		}
		if matched == "" {
			break
		}
		t = strings.TrimSpace(t[:len(t)-len(matched)])
	}
	a := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(artist), " - Topic"))
	return t, a
}
