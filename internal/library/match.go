package library

import "strings"

func normalizeForMatch(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, " - topic")
	for _, suf := range []string{
		"(official music video)", "(official video)", "(official lyric video)",
		"(lyric video)", "(lyrics)", "(audio)", "(official audio)",
		"[official music video]", "[official video]", "[lyrics]",
	} {
		s = strings.TrimSuffix(s, suf)
	}
	return strings.TrimSpace(s)
}

func MatchKey(t Track) string {
	return normalizeForMatch(t.Artist) + "|" + normalizeForMatch(t.Title)
}

func Match(library []Track, t Track) (Track, bool) {
	sig := MatchKey(t)
	for i := range library {
		lt := library[i]
		if lt.FilePath == "" {
			continue
		}
		if MatchKey(lt) == sig {
			return lt, true
		}
	}
	return Track{}, false
}
