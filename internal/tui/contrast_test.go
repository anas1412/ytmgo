package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestSelectedRowIsReadable(t *testing.T) {
	for _, sc := range schemes {
		fg := onAccentFor(sc)
		if got := contrastRatio(fg, sc.primary); got < minSelectedContrast {
			t.Errorf("%s: selected row %s on fill %s is %.2f:1, want %.2f:1",
				sc.name, fg, sc.primary, got, minSelectedContrast)
		}
	}
	for _, v := range []struct{ name, accent string }{
		{"ytmgo light", "#6d28d9"},
		{"ytmgo dark", "#7c3aed"},
	} {
		if got := contrastRatio("#ffffff", v.accent); got < minSelectedContrast {
			t.Errorf("%s: white on accent %s is %.2f:1, want %.2f:1",
				v.name, v.accent, got, minSelectedContrast)
		}
	}
}

func TestEveryThemeSetsOnAccent(t *testing.T) {
	defer ApplyTheme(ThemeTerminal)
	for _, th := range themeOrder {
		ApplyTheme(th)
		if colorOnAccent == nil || fmt.Sprintf("%v", colorOnAccent) == "" {
			t.Errorf("%s: onAccent is unset", th)
		}
		if fmt.Sprintf("%v", colorOnAccent) == fmt.Sprintf("%v", colorAccent) {
			t.Errorf("%s: onAccent equals the accent it is written on", th)
		}
	}
}

func TestSelectedRowRendersInOnAccent(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	defer ApplyTheme(ThemeTerminal)

	fgParams := func(c lipgloss.TerminalColor) string {
		r := lipgloss.NewStyle().Foreground(c).Render("x")
		return strings.Trim(r[:strings.Index(r, "x")], "\x1b[m")
	}

	for _, sc := range schemes {
		ApplyTheme(sc.name)
		got := renderListItemBlock("1. Title", "  Artist", true, true, 40)
		if want := fgParams(colorOnAccent); !strings.Contains(got, want) {
			t.Errorf("%s: selected playing row does not use onAccent %s (%s)",
				sc.name, onAccentFor(sc), want)
		}
		if bad := fgParams(lipgloss.Color(sc.active)); strings.Contains(got, bad) {
			t.Errorf("%s: selected row still writes in the playing colour %s", sc.name, sc.active)
		}
	}
}

func TestReportSelectedContrast(t *testing.T) {
	for _, sc := range schemes {
		fg := onAccentFor(sc)
		fmt.Printf("%-16s fill %s  text %s  %.2f:1   (was: title %.2f, playing %.2f)\n",
			sc.name, sc.primary, fg,
			contrastRatio(fg, sc.primary),
			contrastRatio(sc.title, sc.primary),
			contrastRatio(sc.active, sc.primary))
	}
}

func TestSelectedRowIsHighlightedToTheEnd(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	defer ApplyTheme(ThemeTerminal)

	bgParams := func(c lipgloss.TerminalColor) string {
		r := lipgloss.NewStyle().Background(c).Render("x")
		return strings.Trim(r[:strings.Index(r, "x")], "\x1b[m")
	}

	for _, th := range themeOrder {
		ApplyTheme(th)
		row := renderAlbumTrackLine("001. ", "A Song", " · Someone", "4:39", true, 60)
		want := bgParams(colorAccent)

		i := strings.LastIndex(row, "4:39")
		if i < 0 {
			t.Errorf("%s: the duration is missing from the row", th)
			continue
		}
		before := row[:i]
		if r := strings.LastIndex(before, "\x1b[0m"); r >= 0 {
			before = before[r:]
		}
		if !strings.Contains(before, want) {
			t.Errorf("%s: the highlight is reset before the duration — it sits on the panel colour", th)
		}
	}
}
