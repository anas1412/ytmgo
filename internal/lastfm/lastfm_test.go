package lastfm

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSign(t *testing.T) {
	got := sign(map[string]string{"method": "auth.getToken", "api_key": "k"}, "s")
	if want := "fcb68e4c03131d77e8851e889687a441"; got != want {
		t.Fatalf("sign = %s, want %s", got, want)
	}
	with := sign(map[string]string{"method": "auth.getToken", "api_key": "k", "format": "json", "callback": "x"}, "s")
	if with != got {
		t.Fatal("format/callback leaked into the signature")
	}
}

func TestShouldScrobble(t *testing.T) {
	for _, tc := range []struct {
		pos, dur float64
		want     bool
		why      string
	}{
		{20, 30, false, "30s or shorter never counts"},
		{100, 200, true, "halfway counts"},
		{99, 200, false, "just under halfway does not"},
		{240, 1000, true, "four minutes counts however long the track"},
		{239, 1000, false, "just under four minutes does not"},
		{15.5, 31, true, "half of 31 is 15.5"},
	} {
		if got := ShouldScrobble(tc.pos, tc.dur); got != tc.want {
			t.Errorf("ShouldScrobble(%v, %v) = %v: %s", tc.pos, tc.dur, got, tc.why)
		}
	}
}

func TestNotAuthorizedIsDistinct(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"error":14,"message":"This token has not been authorized"}`))
	}))
	defer srv.Close()
	old := endpoint
	endpoint = srv.URL
	defer func() { endpoint = old }()

	err := callWith("k", "s", "GET", map[string]string{"method": "auth.getSession", "token": "t"}, nil)
	if !errors.Is(err, ErrNotAuthorized) {
		t.Fatalf("got %v, want ErrNotAuthorized", err)
	}
}

func TestScrobbleAfter(t *testing.T) {
	for _, c := range []struct {
		duration, want float64
		ok             bool
	}{
		{180, 90, true},
		{600, 240, true},
		{30, 0, false},
		{0, 0, false},
	} {
		got, ok := ScrobbleAfter(c.duration)
		if got != c.want || ok != c.ok {
			t.Errorf("ScrobbleAfter(%v) = %v, %v; want %v, %v", c.duration, got, ok, c.want, c.ok)
		}
		if ok && (ShouldScrobble(got-1, c.duration) || !ShouldScrobble(got, c.duration)) {
			t.Errorf("ShouldScrobble disagrees with ScrobbleAfter at %v", c.duration)
		}
	}
}
