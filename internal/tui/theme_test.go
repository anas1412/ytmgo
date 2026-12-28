package tui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"ytmgo/internal/settings"
)

func TestSchemesAreDistinct(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	seen := map[string]Theme{}
	for _, sc := range schemes {
		ApplyTheme(sc.name)
		k := fmt.Sprintf("%v|%v|%v",
			styleLogo.GetForeground(), styleDoneLabel.GetForeground(), styleErrorLabel.GetForeground())
		if prev, dup := seen[k]; dup {
			t.Errorf("%s and %s render the same accent", sc.name, prev)
		}
		seen[k] = sc.name
		if paintBackground != !detectedDark {
			t.Errorf("%s: paints background = %v on a dark=%v terminal", sc.name, paintBackground, detectedDark)
		}
	}
	for _, tt := range []Theme{ThemeTerminal, ThemeYtmgo} {
		ApplyTheme(tt)
		if paintBackground {
			t.Errorf("%s must leave the terminal background alone", tt)
		}
	}
}

func TestDarkTerminalKeepsTransparency(t *testing.T) {
	defer func() { detectedDark = true; ApplyTheme(ThemeTerminal) }()

	const line = "\x1b[38;2;1;2;3mfoo\x1b[39m\x1b[49m bar"
	m := Model{width: 40}

	detectedDark = true
	for _, th := range themeOrder {
		ApplyTheme(th)
		if paintBackground {
			t.Errorf("%s paints over a dark terminal's transparency", th)
		}
		if got := m.paintBg(line); got != line {
			t.Errorf("%s lays a backdrop on a dark terminal", th)
		}
	}

	detectedDark = false
	painted := 0
	for _, th := range themeOrder {
		ApplyTheme(th)
		if paintBackground {
			painted++
		}
	}
	if painted == 0 {
		t.Error("no theme paints on a light terminal — pale text would be unreadable")
	}
}

func TestThemesAllRender(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	for _, th := range themeOrder {
		ApplyTheme(th)
		m := worstCaseModel(t, 150, 40)
		checkPanelGeometry(t, m, 150, 40, "theme "+string(th))
		if got := ParseTheme(string(th)); got != th {
			t.Errorf("ParseTheme(%q) = %q", th, got)
		}
	}
	if got := ParseTheme("nonsense"); got != ThemeTerminal {
		t.Errorf("unknown theme should fall back to the default, got %q", got)
	}
}

func TestThemeSwapsColours(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	ApplyTheme(Theme("gruvbox"))
	dark := stylePanelTitle.GetForeground()
	ApplyTheme(ThemeTerminal)
	term := stylePanelTitle.GetForeground()
	if dark == term {
		t.Errorf("terminal palette did not reach the built styles (both %v)", dark)
	}
	ApplyTheme(Theme("gruvbox"))
	if back := stylePanelTitle.GetForeground(); back != dark {
		t.Errorf("switching back gave %v, want %v", back, dark)
	}
}

func TestLegacyAutoStillResolves(t *testing.T) {
	if got := ParseTheme("auto"); got != ThemeYtmgo {
		t.Errorf(`ParseTheme("auto") = %q, want %q`, got, ThemeYtmgo)
	}
	for _, tr := range themeOrder {
		if tr == "auto" {
			t.Error(`"auto" is still in themeOrder`)
		}
	}
}

func TestDefaultIsTerminal(t *testing.T) {
	if got := ParseTheme(settings.Defaults().Theme); got != ThemeTerminal {
		t.Errorf("shipped default resolves to %q, want %q", got, ThemeTerminal)
	}
	if themeOrder[0] != ThemeTerminal || themeOrder[1] != ThemeYtmgo {
		t.Errorf("cycle starts %v, want [terminal ytmgo ...]", themeOrder[:2])
	}
	if len(themeOrder) != len(schemes)+2 {
		t.Errorf("cycle has %d entries, want %d", len(themeOrder), len(schemes)+2)
	}
}

func TestNamedSchemePaintsEveryLine(t *testing.T) {
	defer func() { detectedDark = true; ApplyTheme(ThemeTerminal) }()
	detectedDark = false
	ApplyTheme(Theme("dracula"))

	m := Model{width: 40}
	bg := sgrColor(colorBg, 48)
	if bg == "" {
		t.Fatal("scheme has no background colour")
	}

	line := "\x1b[38;2;1;2;3mfoo\x1b[39m\x1b[49m bar"
	out := m.paintBg(line)

	if !strings.HasPrefix(out, bg) {
		t.Errorf("line does not open with the scheme background: %.40q", out)
	}
	if strings.Contains(out, "\x1b[49m") {
		t.Error("line still hands the backdrop back mid-line")
	}
	if w := lipgloss.Width(out); w != 40 {
		t.Errorf("painted line is %d cells, want the full 40", w)
	}

	for _, th := range []Theme{ThemeTerminal, ThemeYtmgo} {
		ApplyTheme(th)
		if got := m.paintBg(line); got != line {
			t.Errorf("%s must leave the line untouched", th)
		}
	}
}

func TestSearchFieldFitsItsBox(t *testing.T) {
	for _, termW := range []int{80, 110, 152, 200, 400} {
		m := worstCaseModel(t, termW, 40)
		boxContent := searchBoxWidth(termW) - 2*searchBoxPadding

		if m.searchInput.Width != searchInputWidth(termW) {
			t.Errorf("%d cols: input width is %d, want %d — the resize did not size it to its box",
				termW, m.searchInput.Width, searchInputWidth(termW))
		}
		for _, n := range []int{0, 5, 23, 40, 200} {
			m.searchInput.SetValue(strings.Repeat("a", n))
			if w := lipgloss.Width(m.searchInput.View()); w > boxContent {
				t.Errorf("%d cols: value of %d chars renders %d cells, box holds %d",
					termW, n, w, boxContent)
			}
		}
	}

	m := worstCaseModel(t, 200, 50)

	m.searchInput.SetValue(strings.Repeat("z", 120))
	header := m.renderHeader()
	if strings.Contains(header, "\n") {
		t.Error("header wrapped to a second line")
	}
	if !strings.Contains(header, "Settings") {
		t.Error("header lost its page tabs to the search field")
	}
	if !strings.Contains(m.renderHelpBar(), "ytmgo") {
		t.Error("help bar is not carrying the wordmark")
	}
}

func TestSearchFieldFillOnlyWhenPainted(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	for _, th := range themeOrder {
		ApplyTheme(th)
		m := worstCaseModel(t, 150, 40)
		header := m.renderHeader()
		fill := sgrColor(colorBgHover, 48)
		got := fill != "" && strings.Contains(header, fill)
		if got != paintBackground {
			t.Errorf("%s: header fill = %v, want %v", th, got, paintBackground)
		}
		if paintBackground && !strings.Contains(header, "\x1b[49m") {
			t.Errorf("%s: the field's fill is never closed", th)
		}
	}
}

func TestNoInvisibleText(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	same := func(a, b lipgloss.TerminalColor) bool {
		if a == nil || b == nil {
			return false
		}
		if _, no := a.(lipgloss.NoColor); no {
			return false
		}
		if _, no := b.(lipgloss.NoColor); no {
			return false
		}
		return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
	}
	ApplyTheme(ThemeTerminal)
	if !same(colorTextDim, colorBgHover) {
		t.Log("note: terminal no longer maps textDim and bgHover to one slot")
	}

	for _, th := range themeOrder {
		ApplyTheme(th)
		for _, s := range []struct {
			name  string
			style lipgloss.Style
		}{
			{"placeholder", textinputPlaceholder},
			{"search text", textinputStyle},
			{"search box", styleSearchBox},
			{"search box focused", styleSearchBoxFocused},
		} {
			if same(s.style.GetForeground(), s.style.GetBackground()) {
				t.Errorf("%s: %s draws its text in its own background colour", th, s.name)
			}
		}
	}
}

func TestNoLiteralANSIInFrames(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	re := regexp.MustCompile(`[^\x1b]\[[0-9;]+m`)
	for _, th := range themeOrder {
		ApplyTheme(th)
		m := worstCaseModel(t, 150, 40)
		for line := range strings.SplitSeq(m.View(), "\n") {
			if loc := re.FindString(line); loc != "" {
				t.Fatalf("%s: frame contains a literal ANSI fragment %q — an inner escape was mangled", th, loc)
			}
		}
	}
}
