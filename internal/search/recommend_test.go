package search

import (
	"testing"

	"ytmgo/internal/ytmusic"
)

func TestRecommendationsStayRelated(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: skipping network test")
	}

	hits, err := ytmusic.Search("Beneath the Mask Persona 5", 1)
	if err != nil || len(hits) == 0 {
		t.Skipf("live search unavailable: %v", err)
	}
	seed := hits[0].VideoID

	for range 3 {
		recs, err := FetchRecommendations(1, []string{seed})
		if err != nil {
			t.Skipf("live radio unavailable: %v", err)
		}
		if len(recs) == 0 {
			t.Fatal("autoplay got nothing from a working radio — no headroom for dedupe")
		}
		if recs[0].ID == seed {
			t.Error("recommended the seed back")
		}
	}
}

func TestNoSeedsMeansNoRecommendations(t *testing.T) {
	got, err := FetchRecommendations(10, nil)
	if err != nil {
		t.Fatalf("no seeds should not be an error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d recommendations from no seeds (first: %q) — filler is back",
			len(got), got[0].Title)
	}
}

func TestSeeds(t *testing.T) {
	ids := []string{"dQw4w9WgXcQ", "/home/me/Music/a.mp3", "dQw4w9WgXcQ", "123456", "9bZkp7q19f0", "kJQP7kiw5Fk", "OPf0YbXqDm0", "JGwWNGJdvx8"}
	got := Seeds(ids, 4)
	want := []string{"dQw4w9WgXcQ", "9bZkp7q19f0", "kJQP7kiw5Fk", "OPf0YbXqDm0"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("seed %d = %q, want %q", i, got[i], want[i])
		}
	}
}
