package ytmusic

import (
	"strings"
)

type HomeItem struct {
	Kind     string
	ID       string
	Title    string
	Subtitle string
	CoverURL string
	Artist   string
}

func homeItem(item any) (HomeItem, bool) {
	if item == nil {
		return HomeItem{}, false
	}
	var sub []string
	runs, _ := dig(item, "subtitle", "runs").([]any)
	for _, r := range runs {
		sub = append(sub, digString(r, "text"))
	}
	it := HomeItem{
		Title:    digString(item, "title", "runs", 0, "text"),
		Subtitle: strings.Join(sub, ""),
		CoverURL: largestThumbnail(dig(item, "thumbnailRenderer", "musicThumbnailRenderer", "thumbnail", "thumbnails")),
	}
	nav := dig(item, "navigationEndpoint")
	if id := digString(nav, "watchEndpoint", "videoId"); id != "" {
		it.Kind, it.ID = "song", id
		for _, r := range runs {
			s := strings.TrimSpace(digString(r, "text"))
			if s != "" && s != "•" && s != "Song" && s != "Video" {
				it.Artist = s
				break
			}
		}
	} else {
		it.ID = digString(nav, "browseEndpoint", "browseId")
		switch digString(nav, "browseEndpoint", "browseEndpointContextSupportedConfigs",
			"browseEndpointContextMusicConfig", "pageType") {
		case "MUSIC_PAGE_TYPE_ALBUM":
			it.Kind = "album"
		case "MUSIC_PAGE_TYPE_PLAYLIST":
			it.Kind = "playlist"
		case "MUSIC_PAGE_TYPE_ARTIST":
			it.Kind = "artist"
		}
	}
	return it, it.Kind != "" && it.ID != "" && it.Title != ""
}
