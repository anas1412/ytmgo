package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func lipglossSGR(c lipgloss.TerminalColor, layer int) string {
	st := lipgloss.NewStyle()
	if layer == 38 {
		st = st.Foreground(c)
	} else {
		st = st.Background(c)
	}
	r := st.Render("x")
	i := strings.Index(r, "m")
	if i < 0 {
		return ""
	}
	return r[:i+1]
}

func TestSgrColorDiffersFromLipgloss(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)

	seen, differ, total := map[string]bool{}, 0, 0
	for _, s := range schemes {
		for _, hex := range []string{
			s.bg, s.panel, s.hover, s.border, s.text, s.dim,
			s.mid, s.title, s.primary, s.active, s.danger, s.warn,
		} {
			if seen[hex] {
				continue
			}
			seen[hex] = true
			total++
			c := lipgloss.Color(hex)
			if sgrColor(c, 38) != lipglossSGR(c, 38) {
				differ++
			}
		}
	}
	if differ == 0 {
		t.Errorf("lipgloss now agrees with sgrColor on all %d scheme colours; sgrColor's comment is stale", total)
	}
	t.Logf("%d of %d distinct scheme colours encode differently", differ, total)
}

func TestNoBackgroundSeam(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	defer func() {
		detectedDark = true
		ApplyTheme(ThemeTerminal)
	}()

	for _, sc := range schemes {
		m := worstCaseModel(t, 150, 40)
		m.npOn = false
		detectedDark = false
		ApplyTheme(sc.name)
		if !paintBackground {
			t.Fatalf("%s: expected to paint its own background", sc.name)
		}

		settings, focused := m, m
		settings.activePage = PageSettings
		focused.searchFocused = true
		frames := map[string]string{
			"stream":   m.View(),
			"settings": settings.View(),
			"search":   focused.View(),
		}

		for _, p := range []struct {
			role string
			c    lipgloss.TerminalColor
		}{{"colorBg", colorBg}, {"colorBgHover", colorBgHover}} {
			mine, theirs := sgrColor(p.c, 48), lipglossSGR(p.c, 48)
			if mine == theirs {
				continue
			}
			for name, f := range frames {
				if strings.Contains(f, mine) && strings.Contains(f, theirs) {
					t.Errorf("%s/%s: %s painted both as %q and as %q — the fill changes shade mid-run",
						sc.name, name, p.role, mine, theirs)
				}
			}
		}
	}
}
