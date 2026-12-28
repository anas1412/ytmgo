package tui

import (
	"strings"
	"testing"

	"ytmgo/internal/settings"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSettingsDoesNotDuplicateOnScreenToggles(t *testing.T) {
	for _, d := range settingDefs {
		switch d.label {
		case "Show Key Hints", "Autoplay":
			t.Errorf("%q is on the Settings page and has its own key too", d.label)
		}
	}
}

func TestSettingsOrder(t *testing.T) {
	want := []string{
		"Playback Mode", "Default Volume",
		"Library Folders", "Download Dir", "Download Format",
		"Search Limit",
		"Theme", "Show Quotes",
		"Copy Link As", "Discord RPC", "Last.fm Scrobbling",
	}
	if len(settingDefs) != len(want) {
		t.Fatalf("the page has %d settings, this test knows %d", len(settingDefs), len(want))
	}
	for i, w := range want {
		if settingDefs[i].label != w {
			t.Errorf("setting %d is %q, want %q", i, settingDefs[i].label, w)
		}
	}
}

func TestKeyTogglesStillPersist(t *testing.T) {
	m := worstCaseModel(t, 150, 40)
	m.settings.ShowHints = true
	m.settings.AutoplayEnabled = false

	if cmd := m.toggleAutoplayAction(); cmd == nil {
		t.Error("toggling autoplay saves nothing")
	}
	if !m.settings.AutoplayEnabled {
		t.Error("autoplay did not flip")
	}
	nm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if cmd == nil {
		t.Error("z saves nothing")
	}
	if nm.(Model).settings.ShowHints {
		t.Error("z did not flip the hints")
	}
}

func TestPlaybackModeLabelsSayWhatHappens(t *testing.T) {
	for _, tc := range []struct {
		mode int
		want string
	}{
		{settings.PlaybackStream, "nothing is saved"},
		{settings.PlaybackHybrid, "Download while playing"},
		{settings.PlaybackOffline, "Download first"},
	} {
		got := settings.PlaybackModeLabel(tc.mode)
		if !strings.Contains(got, tc.want) {
			t.Errorf("mode %d reads %q, want it to mention %q", tc.mode, got, tc.want)
		}
	}
	if got := settings.PlaybackModeLabel(99); got != settings.PlaybackModeLabel(settings.PlaybackStream) {
		t.Errorf("an unknown mode reads %q, want the default's label", got)
	}
	seen := map[string]bool{}
	for _, mode := range []int{settings.PlaybackStream, settings.PlaybackHybrid, settings.PlaybackOffline} {
		l := settings.PlaybackModeLabel(mode)
		if seen[l] {
			t.Errorf("two modes both read %q", l)
		}
		seen[l] = true
	}
}
