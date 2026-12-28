package tui

import (
	"fmt"
	"strings"

	"ytmgo/internal/player"

	"github.com/charmbracelet/lipgloss"
)

type playerRowLayout struct {
	controlsRow, progressRow string

	transportStart, prevEnd, playEnd, transportEnd int

	barStart, barWidth int

	rightStart, autoEnd, shuffleStart, shuffleEnd int
	repeatStart, repeatEnd                        int
	volStart, volDownEnd, volUpStart, volEnd      int
	volBarStart, volBarEnd, volBarCells           int

	compact bool
}

const playerCoverCols = 10

func (m Model) playerCoverSlot() bool {
	idx := m.queue.CurrentIndex()
	return m.queue.Len() > 0 && idx >= 0 && idx < m.queue.Len() &&
		m.playerState != player.StateStopped
}

func (m Model) playerRowLayout() playerRowLayout {
	contentStartX := 3
	innerW := m.width - 6
	if m.playerCoverSlot() {
		contentStartX += playerCoverCols + 2
		innerW -= playerCoverCols + 2
	}
	l := playerRowLayout{compact: innerW < 110, transportStart: contentStartX}

	hint := func(k string) string {
		if !m.settings.ShowHints {
			return ""
		}
		return styleKeyHint.Render(k) + " "
	}
	pHint := hint("[p]")
	spaceHint := hint("[space]")
	nHint := hint("[n]")
	playing := m.playerState == player.StatePlaying
	prevTxt, nextTxt, playTxt := "⏮ Prev", "⏭ Next", "▶ Play"
	if playing {
		playTxt = "⏸ Pause"
	}
	if l.compact {
		prevTxt, nextTxt, playTxt = "⏮", "⏭", "▶"
		if playing {
			playTxt = "⏸"
		}
	}
	playStyle := styleCtrlBtn
	if playing {
		playStyle = styleCtrlBtnActive
	}
	prevGroup := pHint + styleCtrlBtn.Render(prevTxt)
	playGroup := spaceHint + playStyle.Render(playTxt)
	nextGroup := nHint + styleCtrlBtn.Render(nextTxt)
	l.prevEnd = contentStartX + lipgloss.Width(prevGroup)
	l.playEnd = l.prevEnd + 2 + lipgloss.Width(playGroup)
	l.transportEnd = l.playEnd + 2 + lipgloss.Width(nextGroup)
	transport := prevGroup + "  " + playGroup + "  " + nextGroup

	autoStyle := styleModeInactive
	if m.settings.AutoplayEnabled {
		autoStyle = styleModeActive
	}
	autoTxt := "∞ AUTO"
	if l.compact {
		autoTxt = "∞"
	}
	autoLabel := hint("[c]") + autoStyle.Render(autoTxt)

	shuffleStyle := styleModeInactive
	if m.queue.IsShuffle() {
		shuffleStyle = styleModeActive
	}
	shuffleTxt := "⇄ SHFL"
	if l.compact {
		shuffleTxt = "⇄"
	}
	shuffleLabel := hint("[s]") + shuffleStyle.Render(shuffleTxt)

	var repeatTxt string
	var repeatOn bool
	switch {
	case m.queue.IsRepeat():
		repeatTxt, repeatOn = "↻ ONE", true
	case m.queue.IsRepeatAll():
		repeatTxt, repeatOn = "↻ ALL", true
	default:
		repeatTxt, repeatOn = "↻ OFF", false
	}
	repeatStyle := styleModeInactive
	if repeatOn {
		repeatStyle = styleModeActive
	}
	repeatLabel := hint("[r]") + repeatStyle.Render(repeatTxt)

	volDown := styleKeyHint.Render("[-]")
	volUp := styleKeyHint.Render("[+]")
	if !m.settings.ShowHints {
		volDown = styleKeyHint.Render("−")
		volUp = styleKeyHint.Render("+")
	}
	volMid := fmt.Sprintf("%d%%", m.volume)
	if !l.compact {
		l.volBarCells = 20
		volMid = renderSeekBar(float64(m.volume), l.volBarCells) + " " + volMid
	}
	volLabel := volDown + " " + volMid + " " + volUp
	right := autoLabel + "  " + shuffleLabel + "  " + repeatLabel + "  " + volLabel
	rightW := lipgloss.Width(right)

	transportW := l.transportEnd - contentStartX
	l.rightStart = contentStartX + innerW - rightW
	gap := innerW - transportW - rightW
	if gap < 2 {
		gap = 2
		l.rightStart = contentStartX + transportW + gap
	}
	l.controlsRow = transport + strings.Repeat(" ", gap) + right

	cur, tot := "--:--", "--:--"
	if m.duration > 0 && m.playerState != player.StateStopped {
		cur = formatTime(m.displayPosition())
		tot = formatTime(m.duration)
		if len(cur) < len(tot) {
			cur = strings.Repeat(" ", len(tot)-len(cur)) + cur
		}
	}
	hPart, lPart := "", ""
	if m.settings.ShowHints {
		hPart = styleKeyHint.Render("[h]") + " "
		lPart = " " + styleKeyHint.Render("[l]")
	}
	l.barWidth = max(innerW-lipgloss.Width(hPart)-lipgloss.Width(lPart)-len(cur)-len(tot)-2, 5)
	l.barStart = contentStartX + lipgloss.Width(hPart) + len(cur) + 1

	displayPct := 0.0
	if m.duration > 0 {
		displayPct = (m.displayPosition() / m.duration) * 100.0
	}
	l.progressRow = hPart + styleTime.Render(cur) + " " +
		renderSeekBar(displayPct, l.barWidth) + " " +
		styleTime.Render(tot) + lPart

	l.autoEnd = l.rightStart + lipgloss.Width(autoLabel)
	l.shuffleStart = l.autoEnd + 2
	l.shuffleEnd = l.shuffleStart + lipgloss.Width(shuffleLabel)
	l.repeatStart = l.shuffleEnd + 2
	l.repeatEnd = l.repeatStart + lipgloss.Width(repeatLabel)
	l.volStart = l.repeatEnd + 2
	l.volEnd = l.volStart + lipgloss.Width(volLabel)
	l.volDownEnd = l.volStart + lipgloss.Width(volDown)
	l.volUpStart = l.volEnd - lipgloss.Width(volUp)
	if l.volBarCells > 0 {
		l.volBarStart = l.volDownEnd + 1
		l.volBarEnd = l.volBarStart + l.volBarCells
	}
	return l
}
