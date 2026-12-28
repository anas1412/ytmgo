package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	PlaybackStream  = 0
	PlaybackHybrid  = 1
	PlaybackOffline = 2
)

const (
	FormatM4A = "m4a"
	FormatMP3 = "mp3"
)

type Settings struct {
	PlaybackMode      int    `json:"playback_mode"`
	DefaultVolume     int    `json:"default_volume"`
	SearchLimit       int    `json:"search_limit"`
	DownloadDir       string `json:"download_dir"`
	DownloadFormat    string `json:"download_format"`
	ShowQuotes        bool   `json:"show_quotes"`
	ShowHints         bool   `json:"show_hints"`
	DiscordRPCEnabled bool   `json:"discord_rpc_enabled"`
	AutoplayEnabled   bool   `json:"autoplay_enabled"`
	Theme             string `json:"theme"`
	VisualizerOn      bool   `json:"visualizer_on"`
	LyricsOn          bool   `json:"lyrics_on"`
	CopyMusicLinks    bool   `json:"copy_music_links"`
	LastFMSessionKey  string `json:"lastfm_session_key"`
	LastFMUser        string `json:"lastfm_user"`
	LibraryDirs       string `json:"library_dirs"`
}

func Defaults() *Settings {
	return &Settings{
		PlaybackMode:      PlaybackStream,
		DefaultVolume:     80,
		SearchLimit:       20,
		DownloadDir:       "downloads",
		DownloadFormat:    FormatM4A,
		ShowQuotes:        true,
		ShowHints:         true,
		DiscordRPCEnabled: true,
		AutoplayEnabled:   true,
		Theme:             "terminal",
		VisualizerOn:      true,
		LyricsOn:          true,
		CopyMusicLinks:    false,
	}
}

func CopyLinkLabel(musicHost bool) string {
	if musicHost {
		return "music.youtube.com — opens in YouTube Music"
	}
	return "youtube.com — opens anywhere"
}

func DownloadFormatLabel(f string) string {
	switch f {
	case FormatM4A:
		return "M4A (AAC) — best quality, no re-encode"
	case FormatMP3:
		return "MP3 — broadest device compatibility"
	default:
		return "M4A (AAC) — best quality, no re-encode"
	}
}

func DownloadFormatHint(f string) string {
	switch f {
	case FormatM4A:
		return "Recommended: copies AAC directly from YouTube (fast, lossless)"
	case FormatMP3:
		return "Transcodes to MP3 (slower, slight quality loss)"
	default:
		return ""
	}
}

func PlaybackModeLabel(mode int) string {
	switch mode {
	case PlaybackHybrid:
		return "Download while playing"
	case PlaybackOffline:
		return "Download first, then play"
	default:
		return "Stream only — nothing is saved"
	}
}

func (s *Settings) ResolveDownloadDir() string {
	if dir := s.DownloadDir; dir != "" && dir != "downloads" {
		os.MkdirAll(dir, 0755)
		return dir
	}
	base, err := userDataDir()
	if err != nil {
		return "downloads"
	}
	dir := filepath.Join(base, "ytmgo", "downloads")
	os.MkdirAll(dir, 0755)
	return dir
}

func UserDataDir() (string, error) { return userDataDir() }

func userDataDir() (string, error) {
	if runtime.GOOS == "windows" {
		return os.UserCacheDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return xdg, nil
	}
	return filepath.Join(home, ".local", "share"), nil
}

func (s *Settings) ResolveLibraryDirs() []string {
	var out []string
	home, _ := os.UserHomeDir()
	for part := range strings.SplitSeq(s.LibraryDirs, ",") {
		p := strings.TrimSpace(part)
		p = strings.TrimPrefix(p, "file://")
		p = strings.Trim(p, `"'`)
		if runtime.GOOS != "windows" {
			p = strings.ReplaceAll(p, `\ `, " ")
		}
		if p == "" {
			continue
		}
		if p == "~" || strings.HasPrefix(p, "~/") {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
		out = append(out, filepath.Clean(p))
	}
	return out
}
