package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	colorBg, colorBgPanel, colorBgSurface     lipgloss.TerminalColor
	colorBgHover, colorBorder, colorBorderFoc lipgloss.TerminalColor
	colorAccent, colorAccent2, colorAccent3   lipgloss.TerminalColor
	colorText, colorTextDim, colorTextMid     lipgloss.TerminalColor
	colorPlaying, colorDownload, colorDone    lipgloss.TerminalColor
	colorError, colorWarning, colorTitle      lipgloss.TerminalColor
	colorHeader, colorBarFill, colorBarEmpty  lipgloss.TerminalColor
	colorOnAccent                             lipgloss.TerminalColor
)

var (
	barCharFull  = "█"
	barCharEmpty = "░"
)

var (
	panelBorder, panelBorderFocused, styleHeader                    lipgloss.Style
	styleLogo, styleVersion, styleUpdateAvail                       lipgloss.Style
	stylePlayerBox, stylePlayerBoxStopped, styleNowTitle            lipgloss.Style
	styleNowIndicator, styleTime, styleCtrlBtn                      lipgloss.Style
	styleCtrlBtnActive, styleModeActive, styleModeInactive          lipgloss.Style
	styleVolumeLabel, styleCtrlSep                                  lipgloss.Style
	styleDownloadLabel, styleDoneLabel, styleErrorLabel             lipgloss.Style
	stylePanelTitle, styleNavTab, styleNavTabActive                 lipgloss.Style
	styleSettingsLabel, styleSettingsValue, styleSettingsDesc       lipgloss.Style
	styleSettingsBoolOn, styleSettingsBoolOff, styleSettingsOpenBtn lipgloss.Style
	styleHelp, styleHelpKey, styleKeyHint                           lipgloss.Style
	styleStatus, styleStatusIdle, styleStatusErr                    lipgloss.Style
	styleVizLow, styleVizMid, styleVizHigh                          lipgloss.Style
)

func buildStyles() {
	panelBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorder)

	panelBorderFocused = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorderFoc)

	styleHeader = lipgloss.NewStyle().
		Foreground(colorHeader).
		Bold(true)

	styleLogo = lipgloss.NewStyle().
		Foreground(colorAccent).
		Bold(true)

	styleVersion = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleUpdateAvail = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true)

	stylePlayerBox = lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(colorBorder).
		Padding(0, 2, 0, 2)

	stylePlayerBoxStopped = lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(colorTextDim).
		Padding(0, 2, 0, 2)

	styleNowTitle = lipgloss.NewStyle().
		Foreground(colorTitle).
		Bold(true)

	styleNowIndicator = lipgloss.NewStyle().
		Foreground(colorPlaying)

	styleTime = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleCtrlBtn = lipgloss.NewStyle().
		Foreground(colorTextMid).
		Bold(true)

	styleCtrlBtnActive = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true)

	styleModeActive = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true)

	styleModeInactive = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleVolumeLabel = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleCtrlSep = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleDownloadLabel = lipgloss.NewStyle().
		Foreground(colorDownload).
		Bold(true)

	styleDoneLabel = lipgloss.NewStyle().
		Foreground(colorDone).
		Bold(true)

	styleErrorLabel = lipgloss.NewStyle().
		Foreground(colorError).
		Bold(true)

	stylePanelTitle = lipgloss.NewStyle().
		Foreground(colorAccent).
		Bold(true)

	styleNavTab = lipgloss.NewStyle().
		Foreground(colorTextDim).
		PaddingLeft(1).
		PaddingRight(1)

	styleNavTabActive = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true).
		Underline(true).
		PaddingLeft(1).
		PaddingRight(1)

	styleSettingsLabel = lipgloss.NewStyle().
		Foreground(colorAccent).
		Bold(true).
		PaddingLeft(1)

	styleSettingsValue = lipgloss.NewStyle().
		Foreground(colorText).
		PaddingLeft(1)

	styleSettingsDesc = lipgloss.NewStyle().
		Foreground(colorTextDim).
		Italic(true).
		PaddingLeft(3)

	styleSettingsBoolOn = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true)

	styleSettingsBoolOff = lipgloss.NewStyle().
		Foreground(colorTextDim)

	styleSettingsOpenBtn = lipgloss.NewStyle().
		Foreground(colorDownload).
		Bold(true)

	styleHelp = lipgloss.NewStyle().
		Foreground(colorTextDim).
		PaddingLeft(1)

	styleHelpKey = lipgloss.NewStyle().
		Foreground(colorAccent2)

	styleKeyHint = lipgloss.NewStyle().
		Foreground(colorAccent2).
		Bold(true)

	styleStatus = lipgloss.NewStyle().
		Foreground(colorAccent2).
		PaddingLeft(1)

	styleStatusIdle = lipgloss.NewStyle().
		Foreground(colorTextDim).
		PaddingLeft(1).
		Italic(true)

	styleStatusErr = lipgloss.NewStyle().
		Foreground(colorError).
		PaddingLeft(1)

	styleVizLow = lipgloss.NewStyle().Foreground(colorAccent)
	styleVizMid = lipgloss.NewStyle().Foreground(colorAccent2)
	styleVizHigh = lipgloss.NewStyle().Foreground(colorAccent3)

	buildInlineStyles()
}

func renderSeekBar(pct float64, width int) string {
	if width <= 0 {
		return ""
	}
	filled := int(pct / 100.0 * float64(width))
	if filled >= width {
		filled = width - 1
	}
	if filled < 0 {
		filled = 0
	}
	var bar strings.Builder
	bar.WriteString(lipgloss.NewStyle().Foreground(colorBarFill).Render(strings.Repeat("━", filled)))
	bar.WriteString(lipgloss.NewStyle().Foreground(colorAccent2).Bold(true).Render("●"))
	bar.WriteString(lipgloss.NewStyle().Foreground(colorBarEmpty).Render(strings.Repeat("┄", width-filled-1)))
	return bar.String()
}

func renderProgressBar(pct float64, width int) string {
	if width <= 0 {
		return ""
	}
	filled := min(int(pct/100.0*float64(width)), width)

	var bar strings.Builder
	for i := range width {
		if i < filled {
			bar.WriteString(lipgloss.NewStyle().Foreground(colorBarFill).Render(barCharFull))
		} else {
			bar.WriteString(lipgloss.NewStyle().Foreground(colorBarEmpty).Render(barCharEmpty))
		}
	}
	return bar.String()
}
