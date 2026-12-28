package tui

import (
	"ytmgo/internal/downloader"
	"ytmgo/internal/player"
	"ytmgo/internal/proc"
)

func (m *Model) ensurePlayer() {
	if m.player == nil {
		m.player = player.New()
		m.player.SetVolume(m.volume)
	}
}

func (m *Model) ensureDownloader() {
	if m.downloader == nil {
		m.downloader = downloader.New(m.downloadDir(), m.settings.DownloadFormat)
	}
}

func (m *Model) downloadDir() string {
	return m.settings.ResolveDownloadDir()
}

func openInOS(path string) error {
	return proc.Open(path)
}

func (m Model) panelHeight() int {
	overhead := 11
	h := max(m.height-overhead, 1)
	return h
}

func (m Model) visibleItems() int {
	resultsH, npH := m.leftPanelSplit()
	h := m.panelHeight() - 2
	if npH > 0 {
		h = resultsH
	}
	if m.activePage == PageStream {
		strip := 0
		if m.openAlbum != nil || m.openArtist != nil {
			strip = albumStripRows
		}
		if m.streamShowsTracks() {
			n := max(h-strip-1, 1)
			return n
		}
		if strip > 0 {
			n := max((h-1-strip)/2, 1)
			return n
		}
	}
	n := max((h-1)/2, 1)
	return n
}

func (m Model) rightPanelSplit() (queueContentH, lyricsContentH int) {
	if !m.lyricsVisible() {
		return m.panelHeight() - 2, 0
	}
	total := m.panelHeight() - 4
	lyricsContentH = max(total*bottomPaneRatio/100, bottomPaneMin)
	if total-lyricsContentH < topPaneMin {
		lyricsContentH = total - topPaneMin
	}
	return total - lyricsContentH, lyricsContentH
}

const (
	albumStripRows   = 5
	albumArtSlotCols = 10
)

const (
	bottomPaneRatio = 30
	bottomPaneMin   = 6
	topPaneMin      = 7
)

const (
	lyricsMinRows = bottomPaneMin
	queueMinRows  = topPaneMin
)

func (m Model) lyricsFits() bool {
	return m.panelHeight()-4 >= lyricsMinRows+queueMinRows
}

func (m Model) lyricsVisible() bool {
	return m.lyricsOn && m.activePage != PageSettings && m.lyricsFits()
}

const (
	npMinRows      = bottomPaneMin
	resultsMinRows = topPaneMin
)

func (m Model) leftPanelSplit() (resultsH, npH int) {
	full := m.panelHeight() - 2
	if !m.npVisible() {
		return full, 0
	}
	total := m.panelHeight() - 4
	if total < npMinRows+resultsMinRows {
		return full, 0
	}
	npH = max(total*bottomPaneRatio/100, bottomPaneMin)
	if total-npH < topPaneMin {
		npH = total - topPaneMin
	}
	return total - npH, npH
}

func (m Model) npFits() bool {
	return m.panelHeight()-4 >= npMinRows+resultsMinRows
}

func (m Model) queueVisibleItems() int {
	qh, _ := m.rightPanelSplit()
	n := max((qh-1)/2, 1)
	return n
}

func (m Model) settingsVisibleItems() int {
	contentH := m.panelHeight() - 3
	vis := m.settingsFit(m.settingsInnerWidth(), contentH-2) - m.settingsOffset
	if vis < 1 {
		return 1
	}
	return vis
}

func (m Model) settingsInnerWidth() int {
	panelWidth := max((m.width-2)/2-2, 10)
	return max(1, panelWidth-2)
}

func (m *Model) clampSearchOffset() {
	vis := m.visibleItems()
	if m.searchCursor < m.searchOffset {
		m.searchOffset = m.searchCursor
	}
	if m.searchCursor >= m.searchOffset+vis {
		m.searchOffset = m.searchCursor - vis + 1
	}
}

func (m *Model) clampLibraryOffset() {
	vis := m.visibleItems()
	n := len(m.filteredLibrary())
	if n == 0 {
		m.libraryCursor = 0
		m.libraryOffset = 0
		return
	}
	if m.libraryCursor >= n {
		m.libraryCursor = n - 1
	}
	if m.libraryCursor < 0 {
		m.libraryCursor = 0
	}
	if m.libraryCursor < m.libraryOffset {
		m.libraryOffset = m.libraryCursor
	}
	if m.libraryCursor >= m.libraryOffset+vis {
		m.libraryOffset = m.libraryCursor - vis + 1
	}
}

func (m *Model) clampFavoritesOffset() {
	vis := m.visibleItems()
	n := len(m.favorites)
	if n == 0 {
		m.favCursor = 0
		m.favOffset = 0
		return
	}
	if m.favCursor >= n {
		m.favCursor = n - 1
	}
	if m.favCursor < 0 {
		m.favCursor = 0
	}
	if m.favCursor < m.favOffset {
		m.favOffset = m.favCursor
	}
	if m.favCursor >= m.favOffset+vis {
		m.favOffset = m.favCursor - vis + 1
	}
}

func (m *Model) clampHistoryOffset() {
	vis := m.visibleItems()
	n := len(m.history)
	if n == 0 {
		m.historyCursor = 0
		m.historyOffset = 0
		return
	}
	if m.historyCursor >= n {
		m.historyCursor = n - 1
	}
	if m.historyCursor < 0 {
		m.historyCursor = 0
	}
	if m.historyCursor < m.historyOffset {
		m.historyOffset = m.historyCursor
	}
	if m.historyCursor >= m.historyOffset+vis {
		m.historyOffset = m.historyCursor - vis + 1
	}
}

func (m *Model) clampQueueOffset() {
	vis := m.queueVisibleItems()
	n := m.queue.Len()
	if n == 0 {
		m.queueCursor = 0
		m.queueOffset = 0
		return
	}
	if m.queueCursor >= n {
		m.queueCursor = n - 1
	}
	if m.queueCursor < 0 {
		m.queueCursor = 0
	}
	if m.queueCursor < m.queueOffset {
		m.queueOffset = m.queueCursor
	}
	if m.queueCursor >= m.queueOffset+vis {
		m.queueOffset = m.queueCursor - vis + 1
	}
}

func (m *Model) clampSettingsOffset() {
	vis := m.settingsVisibleItems()
	maxItem := len(settingDefs) - 1

	if m.settingsCursor > maxItem {
		m.settingsCursor = maxItem
	}
	if m.settingsCursor < 0 {
		m.settingsCursor = 0
	}
	if m.settingsCursor < m.settingsOffset {
		m.settingsOffset = m.settingsCursor
	}
	if m.settingsCursor >= m.settingsOffset+vis {
		m.settingsOffset = m.settingsCursor - vis + 1
	}
}

func (m *Model) moveCursorToEdge(bottom bool) {
	pick := func(n int) int {
		if bottom {
			return n - 1
		}
		return 0
	}
	if m.activePage == PageSettings {
		if !m.settingsEditField {
			m.settingsCursor = pick(len(settingDefs))
			m.clampSettingsOffset()
		}
		return
	}
	if m.activePanel == PanelQueue {
		if n := m.queue.Len(); n > 0 {
			m.queueCursor = pick(n)
			m.clampQueueOffset()
		}
		return
	}
	switch m.activePage {
	case PageHistory:
		if n := len(m.history); n > 0 {
			m.historyCursor = pick(n)
			m.clampHistoryOffset()
		}
	case PageFavorites:
		if n := len(m.favorites); n > 0 {
			m.favCursor = pick(n)
			m.clampFavoritesOffset()
		}
	case PagePlaylists:
		m.plCursor = pick(m.plLen())
		m.clampPlOffset()
	case PageLibrary:
		if n := len(m.filteredLibrary()); n > 0 {
			m.libraryCursor = pick(n)
			m.clampLibraryOffset()
		}
	default:
		if n := m.streamListLen(); n > 0 {
			m.searchCursor = pick(n)
			m.clampSearchOffset()
		}
	}
}

func (m *Model) switchPage(page Page) {
	m.activePage = page
	m.searchFocused = false

	switch page {
	case PageStream:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = "Search"
		m.activePanel = PanelSearch
		m.searchCursor = 0
		m.searchOffset = 0
		m.settingsEditField = false
	case PageFavorites:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = ""
		m.activePanel = PanelSearch
		m.favCursor = 0
		m.favOffset = 0
		m.settingsEditField = false
	case PageDownloads:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = ""
		m.activePanel = PanelSearch
		m.settingsEditField = false
	case PageLibrary:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = "Filter library…"
		m.activePanel = PanelSearch
		m.libraryCursor = 0
		m.libraryOffset = 0
		m.settingsEditField = false
	case PageHistory:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = ""
		m.activePanel = PanelSearch
		m.historyCursor = 0
		m.historyOffset = 0
		m.settingsEditField = false
		m.historyLoaded = false
	case PagePlaylists:
		m.searchInput.SetValue("")
		m.searchInput.Placeholder = ""
		m.activePanel = PanelSearch
		m.plOpen = nil
		m.plCursor, m.plOffset = 0, 0
		m.settingsEditField = false
		m.reloadPlaylists()
	case PageSettings:
		m.searchInput.Blur()
		m.activePanel = PanelSearch
		m.settingsCursor = 0
		m.settingsOffset = 0
		m.settingsEditField = false
	}
}

func (m *Model) startSettingsEdit() {
	m.settingsEditField = true
	current := ""
	if m.settingsCursor >= 0 && m.settingsCursor < len(settingDefs) {
		if get := settingDefs[m.settingsCursor].editGet; get != nil {
			current = get(m)
		}
	}
	m.settingsEditInput.SetValue(current)
	m.settingsEditInput.Focus()
}
