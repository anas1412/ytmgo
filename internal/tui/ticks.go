package tui

import (
	"time"

	"ytmgo/internal/player"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleTick(msg tickMsg) (tea.Model, tea.Cmd) {
	if m.player == nil && m.playerState == player.StatePlaying && m.duration > 0 {
		m.position += 0.5
		m.lastPosition = m.position
		m.lastPositionAt = time.Now()
		if m.position >= m.duration {
			m.position = 0
			if t, ok := m.queue.Next(); ok {
				m.queueCursor = m.queuePlaceOf(m.queue.CurrentIndex())
				m.duration = float64(t.DurationSec)
				m.setStatus("Now playing: " + t.Title)
			} else {
				m.playerState = player.StateStopped
			}
		}
	}
	if m.statusMessage != "" && m.err == nil && !m.isConfirming() && !m.statusMessageSetAt.IsZero() && time.Since(m.statusMessageSetAt) >= 3*time.Second {
		m.clearStatus()
	}
	var cmds []tea.Cmd
	if m.statusMessage == "" && m.err == nil {
		m.tickCount++
		if m.settings.ShowQuotes {
			if m.tickCount >= quoteRotateEvery {
				m.tickCount = 0
				m.fallbackIdx++
				if m.fallbackIdx >= len(fallbackQuotes) {
					m.fallbackIdx = 0
				}
				m.currentQuote = fallbackQuotes[m.fallbackIdx]
				m.quoteSeq++
				cmds = append(cmds, fetchQuoteCmd(m.quoteSeq))
			}
		} else {
			if m.tickCount >= idleTipRotateEvery {
				m.advanceTip()
			}
		}
	}
	cmds = append(cmds, tickCmd())
	return m, tea.Batch(cmds...)
}

func (m Model) handlePlayerTick(msg playerTickMsg) (tea.Model, tea.Cmd) {
	if m.playerState == player.StatePlaying && !m.vizDrivesRedraw() {
		return m, playerTickCmd()
	}
	m.playerTicking = false
	return m, nil
}

func (m Model) vizDrivesRedraw() bool {
	return m.npVisible() && m.viz != nil
}
