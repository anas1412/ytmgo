package lastfm

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	apiKey    = "5dccbd49d803b8805b7ad0add8579568"
	apiSecret = "22c811072e947bf9b04d56f12d6dc660"
)

var endpoint = "https://ws.audioscrobbler.com/2.0/"

var httpClient = &http.Client{Timeout: 15 * time.Second}

func Configured() bool { return apiKey != "" && apiSecret != "" }

var ErrNotAuthorized = errors.New("lastfm: token not yet approved")

type Session struct {
	User string
	Key  string
}

type Track struct {
	Artist   string
	Title    string
	Album    string
	Duration int
}

func ShouldScrobble(position, duration float64) bool {
	after, ok := ScrobbleAfter(duration)
	return ok && position >= after
}

func ScrobbleAfter(duration float64) (seconds float64, ok bool) {
	if duration <= 30 {
		return 0, false
	}
	return min(duration/2, 240), true
}

func GetToken() (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := call("GET", map[string]string{"method": "auth.getToken"}, &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errors.New("lastfm: no token in response")
	}
	return out.Token, nil
}

func AuthURL(token string) string {
	return "https://www.last.fm/api/auth/?api_key=" + url.QueryEscape(apiKey) + "&token=" + url.QueryEscape(token)
}

func GetSession(token string) (Session, error) {
	var out struct {
		Session struct {
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"session"`
	}
	if err := call("GET", map[string]string{"method": "auth.getSession", "token": token}, &out); err != nil {
		return Session{}, err
	}
	if out.Session.Key == "" {
		return Session{}, errors.New("lastfm: no session key in response")
	}
	return Session{User: out.Session.Name, Key: out.Session.Key}, nil
}

func NowPlaying(sessionKey string, t Track) error {
	return call("POST", trackParams("track.updateNowPlaying", sessionKey, t, time.Time{}), nil)
}

func Scrobble(sessionKey string, t Track, startedAt time.Time) error {
	return call("POST", trackParams("track.scrobble", sessionKey, t, startedAt), nil)
}

func trackParams(method, sessionKey string, t Track, startedAt time.Time) map[string]string {
	p := map[string]string{
		"method": method,
		"sk":     sessionKey,
		"artist": t.Artist,
		"track":  t.Title,
	}
	if t.Album != "" {
		p["album"] = t.Album
	}
	if t.Duration > 0 {
		p["duration"] = strconv.Itoa(t.Duration)
	}
	if !startedAt.IsZero() {
		p["timestamp"] = strconv.FormatInt(startedAt.Unix(), 10)
	}
	return p
}

func sign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k == "format" || k == "callback" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params[k])
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

type apiError struct {
	Code    int    `json:"error"`
	Message string `json:"message"`
}

func call(httpMethod string, params map[string]string, out any) error {
	if !Configured() {
		return errors.New("lastfm: no API key in this build")
	}
	return callWith(apiKey, apiSecret, httpMethod, params, out)
}

func callWith(key, secret, httpMethod string, params map[string]string, out any) error {
	params["api_key"] = key
	params["api_sig"] = sign(params, secret)
	params["format"] = "json"

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}

	var req *http.Request
	var err error
	if httpMethod == "GET" {
		req, err = http.NewRequest("GET", endpoint+"?"+form.Encode(), nil)
	} else {
		req, err = http.NewRequest("POST", endpoint, strings.NewReader(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return fmt.Errorf("lastfm: %w", err)
	}
	req.Header.Set("User-Agent", "ytmgo (https://github.com/anas1412/ytmgo)")

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("lastfm: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("lastfm: %w", err)
	}

	var apiErr apiError
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Code != 0 {
		if apiErr.Code == 14 {
			return ErrNotAuthorized
		}
		return fmt.Errorf("lastfm: %s (error %d)", apiErr.Message, apiErr.Code)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("lastfm: HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("lastfm: decode: %w", err)
		}
	}
	return nil
}
