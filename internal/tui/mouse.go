package tui

import (
	"fmt"
	"strings"
	"time"

	"ytmgo/internal/player"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	clickHeaderLines  = 1
	clickPanelStartY  = 1
	clickPlayerHeight = 5
)

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonWheelUp {
		if m.overLyricsPane(msg.X, msg.Y) {
			m.scrollLyrics(-3)
			return m, nil
		}
		switch m.activePage {
		case PageSettings:
			if !m.settingsEditField && m.settingsCursor > 0 {
				m.settingsCursor--
				m.clampSettingsOffset()
			}
		default:
			switch m.activePanel {
			case PanelSearch:
				switch m.activePage {
				case PageHistory:
					if m.historyCursor > 0 {
						m.historyCursor--
						m.clampHistoryOffset()
					}
				case PageFavorites:
					if m.favTab != favSongs {
						m.moveSavedCursor(-1)
					} else if m.favCursor > 0 {
						m.favCursor--
						m.clampFavoritesOffset()
					}
				case PagePlaylists:
					m.movePlCursor(-1)
				case PageLibrary:
					if m.libraryCursor > 0 {
						m.libraryCursor--
						m.clampLibraryOffset()
					}
				default:
					if m.searchCursor > 0 {
						m.searchCursor--
						m.clampSearchOffset()
					}
				}
			case PanelQueue:
				if m.queueCursor > 0 {
					m.queueCursor--
					m.clampQueueOffset()
				}
			}
		}
		return m, nil
	}
	if msg.Button == tea.MouseButtonWheelDown {
		if m.overLyricsPane(msg.X, msg.Y) {
			m.scrollLyrics(3)
			return m, nil
		}
		switch m.activePage {
		case PageSettings:
			if !m.settingsEditField && m.settingsCursor < len(settingDefs)-1 {
				m.settingsCursor++
				m.clampSettingsOffset()
			}
		default:
			switch m.activePanel {
			case PanelSearch:
				switch m.activePage {
				case PageHistory:
					maxIdx := len(m.history) - 1
					if m.historyCursor < maxIdx {
						m.historyCursor++
						m.clampHistoryOffset()
					}
				case PageFavorites:
					maxIdx := len(m.favorites) - 1
					if m.favTab != favSongs {
						m.moveSavedCursor(1)
					} else if m.favCursor < maxIdx {
						m.favCursor++
						m.clampFavoritesOffset()
					}
				case PagePlaylists:
					m.movePlCursor(1)
				case PageLibrary:
					maxIdx := len(m.filteredLibrary()) - 1
					if m.libraryCursor < maxIdx {
						m.libraryCursor++
						m.clampLibraryOffset()
					}
				default:
					if m.searchCursor < m.streamListLen()-1 {
						m.searchCursor++
						m.clampSearchOffset()
					}
				}
			case PanelQueue:
				if m.queueCursor < m.queue.Len()-1 {
					m.queueCursor++
					m.clampQueueOffset()
				}
			}
		}
		return m, nil
	}

	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		return m.handleClick(msg.X, msg.Y)
	}

	return m, nil
}

func (m Model) overLyricsPane(x, y int) bool {
	queueContentH, lyricsContentH := m.rightPanelSplit()
	if lyricsContentH <= 0 {
		return false
	}
	top := 1 + queueContentH + 2
	return x >= m.width/2 && y >= top && y < top+lyricsContentH+2
}

func (m *Model) scrollLyrics(delta int) {
	_, lyricsContentH := m.rightPanelSplit()
	maxOffset := max(0, len(m.lyricLines)-lyricsContentH)
	m.lyricsFollow = false
	m.lyricsOffset = max(0, min(m.lyricsOffset+delta, maxOffset))
}

func (m Model) settingsItemAtLine(line int) int {
	if line < 0 {
		return m.settingsOffset
	}
	innerW := m.settingsInnerWidth()
	used := 0
	for idx := m.settingsOffset; idx < len(settingDefs); idx++ {
		used += len(m.settingsRow(idx, innerW))
		if line < used {
			return idx
		}
	}
	return len(settingDefs) - 1
}

func (m Model) handleClick(x, y int) (Model, tea.Cmd) {
	if y == 0 {
		renderedTabs := m.headerTabs()
		var tabWidths []int
		for _, rendered := range renderedTabs {
			tabWidths = append(tabWidths, lipgloss.Width(rendered))
		}
		tabsStr := strings.Join(renderedTabs, " ")
		tabsWidth := lipgloss.Width(tabsStr)

		tabsStartX := m.width - tabsWidth - 1
		if x >= tabsStartX && x < tabsStartX+tabsWidth {
			cumX := tabsStartX
			for i, tw := range tabWidths {
				if x >= cumX && x < cumX+tw {
					if m.activePage != Page(i) {
						m.switchPage(Page(i))
					}
					if Page(i) == PageHistory {
						m.loadPlayHistory()
					}
					return m, nil
				}
				cumX += tw + 1
			}
		}

		m.searchFocused = true
		m.searchInput.Focus()
		m.activePanel = PanelSearch
		return m, nil
	}

	if m.activePage == PageSettings {
		panelHeight := m.panelHeight()
		panelsEnd := clickPanelStartY + panelHeight

		if y >= clickPanelStartY && y < panelsEnd {
			if m.searchFocused {
				m.searchFocused = false
				m.searchInput.Blur()
			}

			const clickItemOffsetY = 2

			midX := m.width / 2
			if x < midX {
				m.settingsCursor = m.settingsItemAtLine(y - clickItemOffsetY)
				m.clampSettingsOffset()
			}

			if m.lastClickY == y && !m.lastClickAt.IsZero() && time.Since(m.lastClickAt) < 300*time.Millisecond {
				m.lastClickAt = time.Time{}
				return m.activateSettingsItem()
			}
			m.lastClickAt = time.Now()
			m.lastClickY = y
			return m, nil
		}

		if (y == panelsEnd+4 || y == panelsEnd+5) && m.width > 0 {
			return m.handlePlayerRowClick(x, y == panelsEnd+5)
		}

		return m, nil
	}

	panelHeight := m.panelHeight()
	panelsEnd := clickPanelStartY + panelHeight

	if y >= clickPanelStartY && y < panelsEnd {
		if m.searchFocused {
			m.searchFocused = false
			m.searchInput.Blur()
		}

		const clickItemOffsetY = 2
		const clickLinesPerItem = 2

		midX := m.width / 2
		if x < midX {
			m.activePanel = PanelSearch
			idx := (y - clickItemOffsetY) / clickLinesPerItem
			switch m.activePage {
			case PageHistory:
				idx += m.historyOffset
				switch {
				case idx < 0:
					idx = 0
				case idx >= len(m.history):
					idx = len(m.history) - 1
				}
				m.historyCursor = idx
			case PagePlaylists:
				m.plCursor = idx + m.plOffset
				m.clampPlOffset()
			case PageFavorites:
				idx = (y - clickItemOffsetY - 1) / clickLinesPerItem
				if m.favTab != favSongs {
					m.savedCursor = idx + m.savedOffset
					m.clampSavedOffset()
					break
				}
				idx += m.favOffset
				switch {
				case idx < 0:
					idx = 0
				case idx >= len(m.favorites):
					idx = len(m.favorites) - 1
				}
				m.favCursor = idx
			case PageLibrary:
				tracks := m.filteredLibrary()
				idx += m.libraryOffset
				switch {
				case idx < 0:
					idx = 0
				case idx >= len(tracks):
					idx = len(tracks) - 1
				}
				m.libraryCursor = idx
			default:
				row := y - clickItemOffsetY
				if len(m.browseStrip(1, nil)) > 0 {
					row -= albumStripRows
				}
				if m.streamShowsTracks() {
					idx = row
				} else {
					idx = row / clickLinesPerItem
				}
				idx += m.searchOffset
				switch {
				case idx < 0:
					idx = 0
				case idx >= m.streamListLen():
					idx = m.streamListLen() - 1
				}
				m.searchCursor = idx
			}
		} else {
			queueContentH, _ := m.rightPanelSplit()
			queueBorderY := clickPanelStartY + queueContentH + 2
			if y < queueBorderY {
				m.activePanel = PanelQueue
				idx := (y - clickItemOffsetY) / clickLinesPerItem
				idx += m.queueOffset
				switch {
				case idx < 0:
					idx = 0
				case m.queue.Len() == 0:
					idx = 0
				case idx >= m.queue.Len():
					idx = m.queue.Len() - 1
				}
				m.queueCursor = idx
			}
		}

		if m.lastClickPanel == m.activePanel && m.lastClickY == y && !m.lastClickAt.IsZero() && time.Since(m.lastClickAt) < 300*time.Millisecond {
			m.lastClickAt = time.Time{}
			return m.activateFocusedItem()
		}
		m.lastClickAt = time.Now()
		m.lastClickY = y
		m.lastClickPanel = m.activePanel
		return m, nil
	}

	if (y == panelsEnd+4 || y == panelsEnd+5) && m.width > 0 {
		return m.handlePlayerRowClick(x, y == panelsEnd+5)
	}

	return m, nil
}

func (m Model) handlePlayerRowClick(x int, seekRow bool) (Model, tea.Cmd) {
	l := m.playerRowLayout()

	if seekRow {
		if x >= l.barStart && x < l.barStart+l.barWidth {
			if m.playerState == player.StateStopped || m.duration <= 0 {
				return m, nil
			}
			pct := float64(x-l.barStart) / float64(l.barWidth)
			targetPos := pct * m.duration
			delta := targetPos - m.position
			if m.player != nil {
				m.player.Seek(delta)
			}
			m.position = targetPos
			m.lastPosition = targetPos
			m.lastPositionAt = time.Now()
		}
		return m, nil
	}

	if x >= l.transportStart && x < l.transportEnd {
		switch {
		case x < l.prevEnd:
			if m.queue.Len() > 0 {
				return m, m.prevTrack()
			}
		case x < l.playEnd:
			return m, m.togglePlayPause()
		default:
			if m.queue.Len() > 0 {
				return m, m.nextTrack()
			}
		}
		return m, nil
	}

	if x >= l.rightStart && x < l.volEnd {
		switch {
		case x < l.autoEnd:
			return m, m.toggleAutoplayAction()
		case x >= l.shuffleStart && x < l.shuffleEnd:
			return m, m.toggleShuffleAction()
		case x >= l.repeatStart && x < l.repeatEnd:
			return m, m.cycleRepeatAction()
		case x >= l.volStart && x < l.volDownEnd:
			cmd := m.changeVolume(-5)
			m.setStatus(fmt.Sprintf("Volume: %d%%", m.volume))
			return m, cmd
		case x >= l.volUpStart && x < l.volEnd:
			cmd := m.changeVolume(+5)
			m.setStatus(fmt.Sprintf("Volume: %d%%", m.volume))
			return m, cmd
		case l.volBarCells > 0 && x >= l.volBarStart && x < l.volBarEnd:
			cell := x - l.volBarStart
			pct := 0
			if l.volBarCells > 1 {
				pct = cell * 100 / (l.volBarCells - 1)
			}
			cmd := m.setVolumeTo(pct)
			m.setStatus(fmt.Sprintf("Volume: %d%%", m.volume))
			return m, cmd
		}
	}

	return m, nil
}

func (m Model) activateFocusedItem() (Model, tea.Cmd) {
	cmd := m.activateSelection()
	return m, cmd
}
