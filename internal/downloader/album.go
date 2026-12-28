package downloader

import (
	"fmt"
	"path/filepath"
	"strings"
)

func AlbumDir(parent, artist, album string) string {
	folder := album
	if artist != "" {
		folder = artist + " - " + album
	}
	return filepath.Join(parent, safeSegment(folder))
}

func AlbumStem(n, count int, title string) string {
	width := len(fmt.Sprint(count))
	return fmt.Sprintf("%0*d - %s", width, n, title)
}

func safeSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}
