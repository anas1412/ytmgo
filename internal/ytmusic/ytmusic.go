package ytmusic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	baseURL           = "https://music.youtube.com/youtubei/v1"
	webBaseURL        = "https://www.youtube.com/youtubei/v1"
	clientVersion     = "1.20250310.01.00"
	webClientVersion  = "2.20250310.01.00"
	songsFilterParams = "EgWKAQIIAWoQEAMQBBAJEAoQBRAREBAQFQ%3D%3D"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

type Track struct {
	VideoID        string
	Title          string
	Artist         string
	Album          string
	AlbumBrowseID  string
	ArtistBrowseID string
	Plays          string
	Duration       int
	CoverURL       string
}

func WatchURL(videoID string) string {
	return "https://music.youtube.com/watch?v=" + videoID
}

func ShareURL(videoID string, musicHost bool) string {
	if musicHost {
		return WatchURL(videoID)
	}
	return "https://www.youtube.com/watch?v=" + videoID
}

var videoIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func IsVideoID(s string) bool {
	return videoIDRe.MatchString(s)
}

func Search(query string, limit int) ([]Track, error) {
	body := map[string]any{
		"context": clientContext(),
		"query":   query,
		"params":  songsFilterParams,
	}
	root, err := post("search", body)
	if err != nil {
		return nil, err
	}

	shelf := findKey(root, "musicShelfRenderer")
	if shelf == nil {
		return nil, nil
	}
	contents, _ := dig(shelf, "contents").([]any)

	var tracks []Track
	for _, c := range contents {
		item := dig(c, "musicResponsiveListItemRenderer")
		if item == nil {
			continue
		}
		t, ok := parseSearchItem(item)
		if !ok {
			continue
		}
		tracks = append(tracks, t)
		if limit > 0 && len(tracks) >= limit {
			break
		}
	}
	return tracks, nil
}

func Radio(videoID string, limit int) ([]Track, error) {
	body := map[string]any{
		"context":                       clientContext(),
		"videoId":                       videoID,
		"playlistId":                    "RDAMVM" + videoID,
		"isAudioOnly":                   true,
		"enablePersistentPlaylistPanel": true,
		"tunerSettingValue":             "AUTOMIX_SETTING_NORMAL",
		"params":                        "wAEB",
	}
	root, err := post("next", body)
	if err != nil {
		return nil, err
	}

	panel := findKey(root, "playlistPanelRenderer")
	if panel == nil {
		return nil, fmt.Errorf("ytmusic radio: no playlist panel in response")
	}
	contents, _ := dig(panel, "contents").([]any)

	var tracks []Track
	for _, c := range contents {
		item := dig(c, "playlistPanelVideoRenderer")
		if item == nil {
			item = dig(c, "playlistPanelVideoWrapperRenderer", "primaryRenderer", "playlistPanelVideoRenderer")
		}
		if item == nil {
			continue
		}
		t, ok := parseRadioItem(item)
		if !ok || t.VideoID == videoID {
			continue
		}
		tracks = append(tracks, t)
		if limit > 0 && len(tracks) >= limit {
			break
		}
	}
	return tracks, nil
}

func clientContext() map[string]any {
	return map[string]any{
		"client": map[string]any{
			"clientName":    "WEB_REMIX",
			"clientVersion": clientVersion,
			"hl":            "en",
		},
	}
}

func post(endpoint string, body map[string]any) (any, error) {
	return postTo(baseURL, endpoint, body)
}

func postTo(base, endpoint string, body map[string]any) (any, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("ytmusic %s: marshal: %w", endpoint, err)
	}
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	req, err := http.NewRequest("POST", base+"/"+endpoint+sep+"prettyPrint=false", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("ytmusic %s: request: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", strings.TrimSuffix(base, "/youtubei/v1"))
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ytmusic %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ytmusic %s: HTTP %d", endpoint, resp.StatusCode)
	}

	var root any
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil {
		return nil, fmt.Errorf("ytmusic %s: decode: %w", endpoint, err)
	}
	return root, nil
}

func parseSearchItem(item any) (Track, bool) {
	t := Track{
		VideoID: digString(item, "flexColumns", 0, "musicResponsiveListItemFlexColumnRenderer",
			"text", "runs", 0, "navigationEndpoint", "watchEndpoint", "videoId"),
		Title: digString(item, "flexColumns", 0, "musicResponsiveListItemFlexColumnRenderer",
			"text", "runs", 0, "text"),
	}
	if t.VideoID == "" {
		t.VideoID = digString(item, "overlay", "musicItemThumbnailOverlayRenderer", "content",
			"musicPlayButtonRenderer", "playNavigationEndpoint", "watchEndpoint", "videoId")
	}
	if t.VideoID == "" || t.Title == "" {
		return t, false
	}

	runs, _ := dig(item, "flexColumns", 1, "musicResponsiveListItemFlexColumnRenderer",
		"text", "runs").([]any)
	if last, groups := readByline(&t, runs); groups > 1 {
		t.Duration = parseClock(last)
	}

	t.CoverURL = largestThumbnail(dig(item, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails"))
	return t, true
}

func parseRadioItem(item any) (Track, bool) {
	t := Track{
		VideoID: digString(item, "videoId"),
		Title:   digString(item, "title", "runs", 0, "text"),
	}
	if t.VideoID == "" || t.Title == "" {
		return t, false
	}

	runs, _ := dig(item, "longBylineText", "runs").([]any)
	readByline(&t, runs)

	t.Duration = parseClock(digString(item, "lengthText", "runs", 0, "text"))
	t.CoverURL = largestThumbnail(dig(item, "thumbnail", "thumbnails"))
	return t, true
}

func readByline(t *Track, runs []any) (last string, groups int) {
	groups = 1
	for _, r := range runs {
		s := digString(r, "text")
		if strings.TrimSpace(s) == "•" {
			groups++
			last = ""
			continue
		}
		last += s
		if groups == 1 {
			t.Artist += s
		}
		if t.ArtistBrowseID == "" {
			t.ArtistBrowseID = artistBrowseIDFromRun(r)
		}
		if id := albumBrowseIDFromRun(r); id != "" && t.AlbumBrowseID == "" {
			t.Album, t.AlbumBrowseID = s, id
		}
	}
	return last, groups
}

func artistBrowseIDFromRun(run any) string {
	return browseIDOfType(run, "MUSIC_PAGE_TYPE_ARTIST")
}

func albumBrowseIDFromRun(run any) string {
	return browseIDOfType(run, "MUSIC_PAGE_TYPE_ALBUM")
}

func browseIDOfType(run any, pageType string) string {
	if digString(run, "navigationEndpoint", "browseEndpoint",
		"browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig",
		"pageType") != pageType {
		return ""
	}
	return digString(run, "navigationEndpoint", "browseEndpoint", "browseId")
}

var sizeRe = regexp.MustCompile(`=w\d+-h\d+`)

func largestThumbnail(v any) string {
	thumbs, _ := v.([]any)
	if len(thumbs) == 0 {
		return ""
	}
	url := digString(thumbs[len(thumbs)-1], "url")
	if sizeRe.MatchString(url) {
		url = sizeRe.ReplaceAllString(url, "=w544-h544")
	}
	return url
}

func parseClock(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := 0
	for _, p := range parts {
		var n int
		if _, err := fmt.Sscanf(p, "%d", &n); err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return total
}

func dig(v any, path ...any) any {
	for _, p := range path {
		switch step := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[step]
		case int:
			arr, ok := v.([]any)
			if !ok || step < 0 || step >= len(arr) {
				return nil
			}
			v = arr[step]
		default:
			return nil
		}
		if v == nil {
			return nil
		}
	}
	return v
}

func digString(v any, path ...any) string {
	s, _ := dig(v, path...).(string)
	return s
}

func findAll(v any, key string) []any {
	var out []any
	var walk func(any)
	walk = func(n any) {
		switch t := n.(type) {
		case map[string]any:
			for k, vv := range t {
				if k == key {
					out = append(out, vv)
				}
				walk(vv)
			}
		case []any:
			for _, vv := range t {
				walk(vv)
			}
		}
	}
	walk(v)
	return out
}

func findKey(v any, key string) any {
	switch t := v.(type) {
	case map[string]any:
		if sub, ok := t[key]; ok {
			return sub
		}
		for _, vv := range t {
			if r := findKey(vv, key); r != nil {
				return r
			}
		}
	case []any:
		for _, vv := range t {
			if r := findKey(vv, key); r != nil {
				return r
			}
		}
	}
	return nil
}

var ErrNoLyrics = errors.New("ytmusic: no lyrics")

func PlainLyrics(videoID string) (string, error) {
	root, err := post("next", map[string]any{
		"context": clientContext(),
		"videoId": videoID,
	})
	if err != nil {
		return "", err
	}
	browseID := lyricsBrowseID(root)
	if browseID == "" {
		return "", ErrNoLyrics
	}

	root, err = post("browse", map[string]any{
		"context":  clientContext(),
		"browseId": browseID,
	})
	if err != nil {
		return "", err
	}
	shelf := findKey(root, "musicDescriptionShelfRenderer")
	if shelf == nil {
		return "", ErrNoLyrics
	}
	runs, _ := dig(shelf, "description", "runs").([]any)
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(digString(r, "text"))
	}
	text := strings.TrimSpace(b.String())
	if text == "" {
		return "", ErrNoLyrics
	}
	return text, nil
}

func lyricsBrowseID(root any) string {
	var found string
	var walk func(v any)
	walk = func(v any) {
		if found != "" {
			return
		}
		switch t := v.(type) {
		case map[string]any:
			if b, ok := t["browseId"].(string); ok && strings.HasPrefix(b, "MPLY") {
				found = b
				return
			}
			for _, vv := range t {
				walk(vv)
			}
		case []any:
			for _, vv := range t {
				walk(vv)
			}
		}
	}
	walk(root)
	return found
}

const albumsFilterParams = "EgWKAQIYAWoKEAkQChAFEAMQBA%3D%3D"

type Album struct {
	BrowseID       string
	Title          string
	Artist         string
	ArtistBrowseID string
	Year           string
	Released       string
	CoverURL       string
	Tracks         []Track
}

func SearchAlbums(query string, limit int) ([]Album, error) {
	body := map[string]any{
		"context": clientContext(),
		"query":   query,
		"params":  albumsFilterParams,
	}
	root, err := post("search", body)
	if err != nil {
		return nil, err
	}

	shelf := findKey(root, "musicShelfRenderer")
	if shelf == nil {
		return nil, nil
	}
	contents, _ := dig(shelf, "contents").([]any)

	var albums []Album
	for _, c := range contents {
		item := dig(c, "musicResponsiveListItemRenderer")
		if item == nil {
			continue
		}
		a, ok := parseAlbumItem(item)
		if !ok {
			continue
		}
		albums = append(albums, a)
		if limit > 0 && len(albums) >= limit {
			break
		}
	}
	return albums, nil
}

func AlbumTracks(browseID string) (Album, error) {
	body := map[string]any{
		"context":  clientContext(),
		"browseId": browseID,
	}
	root, err := post("browse", body)
	if err != nil {
		return Album{}, err
	}

	album := Album{BrowseID: browseID}
	header := findKey(root, "musicResponsiveHeaderRenderer")
	if header != nil {
		album.Title = digString(header, "title", "runs", 0, "text")
		album.Artist = digString(header, "straplineTextOne", "runs", 0, "text")
		album.ArtistBrowseID = artistBrowseIDFromRun(dig(header, "straplineTextOne", "runs", 0))
		if runs, _ := dig(header, "subtitle", "runs").([]any); len(runs) > 0 {
			album.Year = digString(runs[len(runs)-1], "text")
		}
		album.CoverURL = largestThumbnail(dig(header, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails"))
	}

	shelf := findKey(root, "musicShelfRenderer")
	if shelf == nil {
		return album, fmt.Errorf("ytmusic album: no tracklist in response")
	}
	contents, _ := dig(shelf, "contents").([]any)
	for _, c := range contents {
		item := dig(c, "musicResponsiveListItemRenderer")
		if item == nil {
			continue
		}
		t := Track{
			VideoID: digString(item, "playlistItemData", "videoId"),
			Title: digString(item, "flexColumns", 0, "musicResponsiveListItemFlexColumnRenderer",
				"text", "runs", 0, "text"),
			Artist:        album.Artist,
			Album:         album.Title,
			AlbumBrowseID: album.BrowseID,
			CoverURL:      album.CoverURL,
		}
		if t.VideoID == "" {
			t.VideoID = digString(item, "overlay", "musicItemThumbnailOverlayRenderer", "content",
				"musicPlayButtonRenderer", "playNavigationEndpoint", "watchEndpoint", "videoId")
		}
		t.Duration = parseClock(digString(item, "fixedColumns", 0,
			"musicResponsiveListItemFixedColumnRenderer", "text", "runs", 0, "text"))
		t.Plays = digString(item, "flexColumns", 2,
			"musicResponsiveListItemFlexColumnRenderer", "text", "runs", 0, "text")
		if t.VideoID == "" || t.Title == "" {
			continue
		}
		album.Tracks = append(album.Tracks, t)
	}
	if len(album.Tracks) == 0 {
		return album, fmt.Errorf("ytmusic album: no playable tracks found")
	}

	if pid := audioPlaylistID(header); pid != "" {
		if ids, err := albumAudioVideoIDs(pid); err == nil && len(ids) == len(album.Tracks) {
			for i := range album.Tracks {
				album.Tracks[i].VideoID = ids[i]
			}
		}
	}
	return album, nil
}

func audioPlaylistID(header any) string {
	var found string
	var walk func(v any)
	walk = func(v any) {
		if found != "" {
			return
		}
		switch t := v.(type) {
		case map[string]any:
			if s, ok := t["playlistId"].(string); ok && strings.HasPrefix(s, "OLAK5uy_") {
				found = s
				return
			}
			for _, vv := range t {
				walk(vv)
			}
		case []any:
			for _, vv := range t {
				walk(vv)
			}
		}
	}
	walk(header)
	return found
}

func albumAudioVideoIDs(playlistID string) ([]string, error) {
	root, err := postTo(webBaseURL, "browse", map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    "WEB",
				"clientVersion": webClientVersion,
				"hl":            "en",
			},
		},
		"browseId": "VL" + playlistID,
	})
	if err != nil {
		return nil, err
	}
	var ids []string
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if lv, ok := t["lockupViewModel"]; ok {
				if id := digString(lv, "contentId"); IsVideoID(id) {
					ids = append(ids, id)
				}
				return
			}
			for _, vv := range t {
				walk(vv)
			}
		case []any:
			for _, vv := range t {
				walk(vv)
			}
		}
	}
	walk(root)
	return ids, nil
}

func parseAlbumItem(item any) (Album, bool) {
	a := Album{
		Title: digString(item, "flexColumns", 0, "musicResponsiveListItemFlexColumnRenderer",
			"text", "runs", 0, "text"),
		BrowseID: digString(item, "navigationEndpoint", "browseEndpoint", "browseId"),
	}
	if !strings.HasPrefix(a.BrowseID, "MPRE") {
		a.BrowseID = digString(item, "overlay", "musicItemThumbnailOverlayRenderer", "content",
			"musicPlayButtonRenderer", "playNavigationEndpoint", "watchPlaylistEndpoint", "playlistId")
	}
	if a.Title == "" || !strings.HasPrefix(a.BrowseID, "MPRE") {
		return a, false
	}
	runs, _ := dig(item, "flexColumns", 1, "musicResponsiveListItemFlexColumnRenderer", "text", "runs").([]any)
	var fields []string
	for _, r := range runs {
		s := digString(r, "text")
		if strings.TrimSpace(s) == "•" || s == "" || s == "Album" || s == "EP" || s == "Single" {
			continue
		}
		fields = append(fields, s)
	}
	if len(fields) > 0 {
		a.Artist = fields[0]
	}
	if len(fields) > 1 {
		a.Year = fields[len(fields)-1]
	}
	a.CoverURL = largestThumbnail(dig(item, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails"))
	return a, true
}

type ArtistPage struct {
	BrowseID    string
	Name        string
	Subscribers string
	ThumbURL    string
	Audience    string
	About       string
	TopSongs    []Track
	Albums      []Album
	Related     []HomeItem
}

func Artist(browseID string) (ArtistPage, error) {
	root, err := post("browse", map[string]any{
		"context":  clientContext(),
		"browseId": browseID,
	})
	if err != nil {
		return ArtistPage{}, err
	}

	a := ArtistPage{BrowseID: browseID}
	if h := findKey(root, "musicImmersiveHeaderRenderer"); h != nil {
		a.Name = digString(h, "title", "runs", 0, "text")
		a.Subscribers = digString(h, "subscriptionButton", "subscribeButtonRenderer",
			"subscriberCountText", "runs", 0, "text")
		a.ThumbURL = largestThumbnail(dig(h, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails"))
		a.Audience = digString(h, "monthlyListenerCount", "runs", 0, "text")
		a.About = digString(h, "description", "runs", 0, "text")
	}

	for _, shelf := range findAll(root, "musicCarouselShelfRenderer") {
		title := digString(shelf, "header", "musicCarouselShelfBasicHeaderRenderer", "title", "runs", 0, "text")
		if title == "Fans might also like" {
			contents, _ := dig(shelf, "contents").([]any)
			for _, c := range contents {
				if it, ok := homeItem(dig(c, "musicTwoRowItemRenderer")); ok && it.Kind == "artist" {
					a.Related = append(a.Related, it)
				}
			}
			continue
		}
		if title != "Albums" && title != "Singles & EPs" && title != "Singles" {
			continue
		}
		contents, _ := dig(shelf, "contents").([]any)
		for _, c := range contents {
			item := dig(c, "musicTwoRowItemRenderer")
			if item == nil {
				continue
			}
			id := digString(item, "navigationEndpoint", "browseEndpoint", "browseId")
			if !strings.HasPrefix(id, "MPREb") {
				continue
			}
			a.Albums = append(a.Albums, Album{
				BrowseID: id,
				Title:    digString(item, "title", "runs", 0, "text"),
				Artist:   a.Name,
				Year:     digString(item, "subtitle", "runs", 0, "text"),
				Released: releaseYear(item),
				CoverURL: largestThumbnail(dig(item, "thumbnailRenderer", "musicThumbnailRenderer", "thumbnail", "thumbnails")),
			})
		}
	}
	if shelf := findKey(root, "musicShelfRenderer"); shelf != nil {
		if pid := digString(shelf, "bottomEndpoint", "browseEndpoint", "browseId"); pid != "" {
			a.TopSongs, _ = artistTopSongs(pid, a.Name)
		}
	}

	if a.Name == "" && len(a.Albums) == 0 {
		return a, fmt.Errorf("ytmusic artist: nothing recognisable in the response")
	}
	return a, nil
}

func artistTopSongs(playlistID, artist string) ([]Track, error) {
	root, err := post("browse", map[string]any{
		"context":  clientContext(),
		"browseId": playlistID,
	})
	if err != nil {
		return nil, err
	}
	return parseSongRows(root, artist), nil
}

func parseSongRows(root any, artist string) []Track {
	var out []Track
	for _, item := range findAll(root, "musicResponsiveListItemRenderer") {
		vid := digString(item, "playlistItemData", "videoId")
		if vid == "" {
			continue
		}
		t := Track{
			VideoID: vid,
			Title: digString(item, "flexColumns", 0, "musicResponsiveListItemFlexColumnRenderer",
				"text", "runs", 0, "text"),
			Artist: digString(item, "flexColumns", 1, "musicResponsiveListItemFlexColumnRenderer",
				"text", "runs", 0, "text"),
			Plays: digString(item, "flexColumns", 2, "musicResponsiveListItemFlexColumnRenderer",
				"text", "runs", 0, "text"),
			Album: digString(item, "flexColumns", 3, "musicResponsiveListItemFlexColumnRenderer",
				"text", "runs", 0, "text"),
			AlbumBrowseID: albumBrowseIDFromRun(dig(item, "flexColumns", 3,
				"musicResponsiveListItemFlexColumnRenderer", "text", "runs", 0)),
			Duration: parseClock(digString(item, "fixedColumns", 0,
				"musicResponsiveListItemFixedColumnRenderer", "text", "runs", 0, "text")),
			CoverURL: largestThumbnail(dig(item, "thumbnail", "musicThumbnailRenderer", "thumbnail", "thumbnails")),
		}
		if t.Artist == "" {
			t.Artist = artist
		}
		if t.Title != "" {
			out = append(out, t)
		}
	}
	return out
}

type Playlist struct {
	ID     string
	Title  string
	Tracks []Track
}

func PlaylistTracks(playlistID string) (Playlist, error) {
	p := Playlist{ID: playlistID}
	root, err := post("browse", map[string]any{
		"context":  clientContext(),
		"browseId": "VL" + strings.TrimPrefix(playlistID, "VL"),
	})
	if err != nil {
		return p, err
	}

	if header := findKey(root, "musicResponsiveHeaderRenderer"); header != nil {
		p.Title = digString(header, "title", "runs", 0, "text")
	}

	shelf := findKey(root, "musicPlaylistShelfRenderer")
	if shelf == nil {
		return p, fmt.Errorf("ytmusic playlist: no tracklist in response")
	}
	contents, _ := dig(shelf, "contents").([]any)
	for _, c := range contents {
		item := dig(c, "musicResponsiveListItemRenderer")
		if item == nil {
			continue
		}
		t, ok := parseSearchItem(item)
		if !ok {
			continue
		}
		if t.Duration == 0 {
			t.Duration = parseClock(digString(item, "fixedColumns", 0,
				"musicResponsiveListItemFixedColumnRenderer", "text", "runs", 0, "text"))
		}
		p.Tracks = append(p.Tracks, t)
	}
	if len(p.Tracks) == 0 {
		return p, fmt.Errorf("ytmusic playlist: no playable tracks found")
	}
	return p, nil
}

func releaseYear(item any) string {
	runs, _ := dig(item, "subtitle", "runs").([]any)
	for _, r := range runs {
		if s := strings.TrimSpace(digString(r, "text")); len(s) == 4 && strings.Trim(s, "0123456789") == "" {
			return s
		}
	}
	return ""
}
