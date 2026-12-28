package ytresolve

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"ytmgo/internal/deps"
	"ytmgo/internal/proc"
)

const resolveTimeout = 60 * time.Second

type Result struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	URL        string  `json:"url"`
	WebpageURL string  `json:"webpage_url"`
	Duration   float64 `json:"duration"`
	Channel    string  `json:"channel"`
}

func Resolve(artist, title string) (*Result, error) {
	query := fmt.Sprintf("%s - %s", artist, strings.TrimSpace(title))
	args := []string{
		"--flat-playlist",
		"--dump-json",
		fmt.Sprintf("ytsearch1:%s", query),
	}

	ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
	defer cancel()
	cmd := proc.CommandContext(ctx, deps.Path("yt-dlp"), args...)
	stdout, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("yt-dlp search timed out after %s", resolveTimeout)
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("yt-dlp search failed: %s (stderr: %s)", err, string(ee.Stderr))
		}
		return nil, fmt.Errorf("yt-dlp search failed: %w", err)
	}

	var result Result
	if err := json.Unmarshal(stdout, &result); err != nil {
		return nil, fmt.Errorf("yt-dlp parse error: %w", err)
	}

	if result.WebpageURL == "" && result.URL != "" {
		result.WebpageURL = result.URL
	}

	return &result, nil
}

func ResolveURL(artist, title string) (string, error) {
	r, err := Resolve(artist, title)
	if err != nil {
		return "", err
	}
	if r.WebpageURL == "" {
		return "", fmt.Errorf("yt-dlp returned empty URL for %s - %s", artist, title)
	}
	return r.WebpageURL, nil
}

func StreamURL(watchURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
	defer cancel()
	cmd := proc.CommandContext(ctx, deps.Path("yt-dlp"),
		"-f", "bestaudio", "--get-url", "--no-playlist", watchURL)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("yt-dlp timed out after %s", resolveTimeout)
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("yt-dlp could not open the track: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("yt-dlp could not open the track: %w", err)
	}
	url, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if !strings.HasPrefix(url, "http") {
		return "", fmt.Errorf("yt-dlp returned no stream for %s", watchURL)
	}
	return url, nil
}
