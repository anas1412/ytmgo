package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"image"

	"ytmgo/internal/coverart"
	"ytmgo/internal/downloader"
	"ytmgo/internal/player"
	"ytmgo/internal/queue"
	"ytmgo/internal/search"
	ver "ytmgo/internal/version"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	styleSearchBox, styleSearchBoxFocused lipgloss.Style
	styleEmpty                            lipgloss.Style
)

const (
	searchBoxMin      = 28
	searchBoxMax      = 60
	searchBoxPadding  = 1
	searchInputChrome = 3
)

func searchBoxWidth(termW int) int {
	w := max(termW/3, searchBoxMin)
	if w > searchBoxMax {
		w = searchBoxMax
	}
	return w
}

func searchInputWidth(termW int) int {
	return searchBoxWidth(termW) - 2*searchBoxPadding - searchInputChrome
}

func buildInlineStyles() {
	well := func(st lipgloss.Style) lipgloss.Style { return st }

	textinputStyle = well(lipgloss.NewStyle().
		Foreground(colorText))
	textinputPlaceholder = well(lipgloss.NewStyle().
		Foreground(colorTextDim).
		Italic(true))
	styleTextDim = lipgloss.NewStyle().Foreground(colorTextDim)

	styleSearchBox = well(lipgloss.NewStyle().
		Foreground(colorText).
		Padding(0, searchBoxPadding).
		Height(1))

	styleSearchBoxFocused = well(lipgloss.NewStyle().
		Foreground(colorAccent2).
		Padding(0, searchBoxPadding).
		Height(1))

	styleEmpty = lipgloss.NewStyle().
		Foreground(colorTextDim).
		PaddingLeft(2).
		PaddingTop(1).
		Italic(true)
}

var (
	textinputStyle       lipgloss.Style
	textinputPlaceholder lipgloss.Style
)

func (m Model) View() string {
	if !m.ready {
		return "Loading…"
	}

	var view string
	switch m.activePage {
	case PageSettings:
		view = m.renderSettingsPage()
	default:
		view = m.renderPage()
	}
	return m.paintBg(m.fillHeight(view))
}

var pageTabs = []struct{ key, label string }{
	{"1", "Stream"},
	{"2", "Favs"},
	{"3", "Library"},
	{"4", "History"},
	{"5", "Downloads"},
	{"6", "Playlists"},
	{"7", "Settings"},
}

func (m Model) tabHint() string {
	return m.hints(styleKeyHint.Render("[tab]") + styleTextDim.Render(" cycle"))
}

func (m Model) headerTabs() []string {
	render := func(keys bool) []string {
		var out []string
		for i, t := range pageTabs {
			label := styleNavTab.Render(t.label)
			if int(m.activePage) == i {
				label = styleNavTabActive.Render(t.label)
			}
			if keys {
				label = styleKeyHint.Render("["+t.key+"]") + " " + label
			}
			out = append(out, label)
		}
		return out
	}
	tabs := render(m.settings.ShowHints)
	left := searchBoxWidth(m.width) + 2 + lipgloss.Width(m.tabHint())
	if !paintBackground {
		left++
	}
	if m.settings.ShowHints && left+lipgloss.Width(strings.Join(tabs, " "))+3 > m.width {
		tabs = render(false)
	}
	return tabs
}

func (m Model) hints(s string) string {
	if m.settings.ShowHints {
		return s
	}
	return ""
}

func (m Model) fillHeight(view string) string {
	if m.height <= 0 || m.width <= 0 {
		return view
	}
	lines := strings.Count(view, "\n") + 1
	if lines >= m.height {
		return view
	}
	blank := strings.Repeat(" ", m.width)
	return view + strings.Repeat("\n"+blank, m.height-lines)
}

func (m Model) paintBg(view string) string {
	if !paintBackground || m.width <= 0 {
		return view
	}
	bgSeq, fgSeq := sgrColor(colorBg, 48), sgrColor(colorText, 38)
	if bgSeq == "" {
		return view
	}
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if pad := m.width - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		line = strings.NewReplacer(
			"\x1b[49m", bgSeq,
			"\x1b[39m", fgSeq,
			"\x1b[0m", "\x1b[0m"+bgSeq+fgSeq,
		).Replace(line)
		lines[i] = bgSeq + fgSeq + line + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}

func fillRun(s string, bg lipgloss.TerminalColor) string {
	seq := sgrColor(bg, 48)
	if seq == "" {
		return s
	}
	return seq + strings.NewReplacer(
		"\x1b[49m", seq,
		"\x1b[0m", "\x1b[0m"+seq,
	).Replace(s) + "\x1b[49m"
}

func sgrColor(c lipgloss.TerminalColor, layer int) string {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", layer, r>>8, g>>8, b>>8)
}

func (m Model) renderPage() string {
	header := m.renderHeader()
	panels := m.renderPanels()
	status := m.renderStatus()
	player := m.renderPlayerBar()
	help := m.renderHelpBar()

	var elements []string
	elements = append(elements, header)
	elements = append(elements, panels)
	if status != "" {
		elements = append(elements, status)
	}
	elements = append(elements, player)
	elements = append(elements, help)

	return lipgloss.JoinVertical(lipgloss.Left, elements...)
}

func (m Model) renderSettingsPage() string {
	header := m.renderHeader()
	panels := m.renderSettingsPanels()
	status := m.renderStatus()
	player := m.renderPlayerBar()
	help := m.renderHelpBar()

	var elements []string
	elements = append(elements, header)
	elements = append(elements, panels)
	if status != "" {
		elements = append(elements, status)
	}
	elements = append(elements, player)
	elements = append(elements, help)

	return lipgloss.JoinVertical(lipgloss.Left, elements...)
}

func (m Model) renderSettingsPanels() string {
	outerWidth := (m.width - 2) / 2
	panelWidth := max(outerWidth-2, 10)
	panelHeight := m.panelHeight()

	titleW := max(1, panelWidth-5)
	contentH := panelHeight - 2

	leftTitle, leftBody := "SETTINGS", m.renderSettingsList(panelWidth, contentH)
	if m.pickingFolder {
		leftTitle, leftBody = "ADD A LIBRARY FOLDER", m.renderFolderPicker(panelWidth, contentH)
	}
	leftPanel := boxTitled(
		stylePanelTitle.Render(truncate(leftTitle, titleW)),
		panelBorderFocused.GetBorderTopForeground(),
		leftBody, panelWidth, contentH)

	rightPanel := boxTitled(
		stylePanelTitle.Render(truncate("KEYBOARD SHORTCUTS", titleW)),
		panelBorder.GetBorderTopForeground(),
		m.renderHelpPanel(panelWidth, contentH), panelWidth, contentH)

	leftover := max(m.width-lipgloss.Width(leftPanel)-lipgloss.Width(rightPanel), 1)
	spacer := strings.Repeat(" ", leftover)

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, spacer, rightPanel)
}

func (m Model) renderHeader() string {
	logo := ""

	boxW := searchBoxWidth(m.width)
	inner := truncate(m.searchInput.View(), boxW-2*searchBoxPadding)
	var searchView string
	if m.searchFocused {
		searchView = styleSearchBoxFocused.Width(boxW).Render(inner)
	} else {
		searchView = styleSearchBox.Width(boxW).Render(inner)
	}
	if paintBackground {
		searchView = fillRun(searchView, colorBgHover)
	}
	if !paintBackground {
		barColor := colorBorder
		if m.searchFocused {
			barColor = colorAccent2
		}
		searchView = lipgloss.NewStyle().Foreground(barColor).Render("│") + searchView
	}

	tabsStr := strings.Join(m.headerTabs(), " ")
	left := lipgloss.JoinHorizontal(lipgloss.Center, logo, searchView, "  ", m.tabHint())

	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(tabsStr)-2, 1)
	spacer := strings.Repeat(" ", gap)

	return truncate(styleHeader.Render(
		lipgloss.JoinHorizontal(lipgloss.Center, left, spacer, tabsStr),
	), m.width)
}

func (m Model) renderPanels() string {
	outerWidth := (m.width - 2) / 2
	panelWidth := max(outerWidth-2, 10)

	panelHeight := m.panelHeight()

	leftBorder := panelBorder
	rightBorder := panelBorder
	if !m.searchFocused {
		if m.activePanel == PanelSearch {
			leftBorder = panelBorderFocused
		}
		if m.activePanel == PanelQueue {
			rightBorder = panelBorderFocused
		}
	}

	fHint := styleKeyHint.Render("[f]")
	xHint := styleKeyHint.Render("[x]")
	aHint := styleKeyHint.Render("[a]")
	eHint := styleKeyHint.Render("[e]")
	panelLabel := "SEARCH RESULTS"
	switch m.activePage {
	case PageHistory:
		cHint := styleKeyHint.Render("[C]")
		panelLabel = "HISTORY  " + xHint + " download  " + cHint + " clear"
	case PageFavorites:
		panelLabel = "FAVORITES" + m.hints("  "+fHint+" unfav  "+xHint+" download")
	case PageDownloads:
		oHint := styleKeyHint.Render("[o]")
		n := 0
		if m.downloader != nil {
			n = len(m.downloader.Jobs())
		}
		panelLabel = fmt.Sprintf("DOWNLOADS %d", n) + m.hints("  "+oHint+" open folder")
	case PagePlaylists:
		panelLabel = m.playlistsLabel()
	case PageLibrary:
		dHint := styleKeyHint.Render("[d]")
		panelLabel = "LIBRARY" + m.hints("  "+dHint+" delete  "+fHint+" add to fav")
		q := m.searchInput.Value()
		if q != "" {
			panelLabel = "LIBRARY  🔍 \"" + q + "\"" + m.hints("  "+dHint+" delete  "+fHint+" add to fav")
		}
	case PageStream:
		switch {
		case m.isLoadingAlbum || m.isLoadingArtist:
			escHint := styleKeyHint.Render("[esc]")
			panelLabel = "LOADING" + m.hints("  "+escHint+" cancel")
		case m.openArtist != nil && m.openAlbum == nil:
			escHint := styleKeyHint.Render("[esc]")
			albHint := styleKeyHint.Render("[A]")
			what := "TOP SONGS"
			if m.artistShowsAlbums {
				what = "RELEASES"
			}
			panelLabel = strings.ToUpper(m.openArtist.Name) + " · " + what +
				m.hints("  "+albHint+" switch  "+aHint+" album  "+escHint+" back")
			if m.artistFilter() != "" {
				panelLabel = strings.ToUpper(m.openArtist.Name) + " · " + what +
					fmt.Sprintf("  🔍 %d", m.streamListLen())
			}
		case m.openAlbum != nil:
			escHint := styleKeyHint.Render("[esc]")
			back := " back"
			if m.openArtist != nil {
				back = " releases"
			}
			panelLabel = "ALBUM" +
				m.hints("  "+aHint+" queue all songs  "+xHint+" download  "+escHint+back)
		case m.albumMode:
			albHint := styleKeyHint.Render("[A]")
			panelLabel = "RELEASES" + m.hints("  "+albHint+" songs  "+xHint+" download album")
		case m.showingRecommendations:
			rHint := styleKeyHint.Render("[R]")
			albHint := styleKeyHint.Render("[A]")
			panelLabel = "RECOMMENDATIONS" + m.hints("  "+rHint+" refresh  "+eHint+" queue all  "+albHint+" artist  "+aHint+" album  "+xHint+" download")
		default:
			albHint := styleKeyHint.Render("[A]")
			panelLabel = "SEARCH RESULTS" + m.hints("  "+eHint+" queue all  "+albHint+" artist  "+aHint+" album  "+xHint+" download  "+fHint+" fav")
		}
	default:
		albHint := styleKeyHint.Render("[A]")
		if m.showingRecommendations {
			rHint := styleKeyHint.Render("[R]")
			panelLabel = "RECOMMENDATIONS" + m.hints("  "+rHint+" refresh  "+eHint+" queue all  "+albHint+" artist  "+aHint+" album  "+xHint+" download")
		} else {
			panelLabel = "SEARCH RESULTS" + m.hints("  "+eHint+" queue all  "+albHint+" artist  "+aHint+" album  "+xHint+" download  "+fHint+" fav")
		}
	}
	if m.plPick != nil {
		panelLabel = m.plPickLabel()
	}
	titleW := max(1, panelWidth-5)
	searchTitle := stylePanelTitle.Render(truncate(panelLabel, titleW))

	resultsH, npH := m.leftPanelSplit()
	contentH := panelHeight - 2
	if npH > 0 {
		contentH = resultsH
	}
	searchContent := m.renderSearchResults(panelWidth, contentH)
	leftPanel := boxTitled(searchTitle, leftBorder.GetBorderTopForeground(),
		indentBlock(searchContent), panelWidth, contentH)

	if npH > 0 {
		npTitle := stylePanelTitle.Render(truncate(m.npPanelTitle(), titleW))
		npPanel := boxTitled(npTitle, panelBorder.GetBorderTopForeground(),
			indentBlock(m.renderNowPlayingPanel(panelWidth, npH)), panelWidth, npH)
		leftPanel = lipgloss.JoinVertical(lipgloss.Top, leftPanel, npPanel)
	}

	queueContentH, lyricsContentH := m.rightPanelSplit()

	dHint := styleKeyHint.Render("[d]")
	dCapHint := styleKeyHint.Render("[D]")
	reorderHint := styleKeyHint.Render("[ctrl+↑↓]")
	queueCount := fmt.Sprintf("%d", m.queue.Len())
	if total := m.queueTotalSecs(); total > 0 {
		queueCount = fmt.Sprintf("%d · %s", m.queue.Len(), formatTotalDuration(total))
	}
	queueTitle := fmt.Sprintf("QUEUE %s", queueCount) +
		m.hints(fmt.Sprintf("  %s remove  %s clear  %s reorder", dHint, dCapHint, reorderHint))
	queueTitleStyled := stylePanelTitle.Render(truncate(queueTitle, titleW))
	queueContent := m.renderQueue(panelWidth, queueContentH)
	queuePanel := boxTitled(queueTitleStyled, rightBorder.GetBorderTopForeground(),
		indentBlock(queueContent), panelWidth, queueContentH)

	rightPanel := queuePanel
	if lyricsContentH > 0 {
		yHint := styleKeyHint.Render("[y]")
		lyricsTitle := "LYRICS" + m.hints("  "+yHint+" hide")
		if t, ok := m.queue.Current(); ok && t.Title != "" {
			lyricsTitle += "  " + t.Title
		}
		lyricsTitleStyled := stylePanelTitle.Render(truncate(lyricsTitle, titleW))
		rows := m.renderLyricsPane(max(1, panelWidth-2), lyricsContentH)
		lyricsContent := padPanel(strings.Join(rows, "\n"), panelWidth, lyricsContentH)
		lyricsPanel := boxTitled(lyricsTitleStyled, panelBorder.GetBorderTopForeground(),
			indentBlock(lyricsContent), panelWidth, lyricsContentH)
		rightPanel = lipgloss.JoinVertical(lipgloss.Top, queuePanel, lyricsPanel)
	}

	leftover := max(m.width-lipgloss.Width(leftPanel)-lipgloss.Width(rightPanel), 1)
	spacer := strings.Repeat(" ", leftover)

	return lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, spacer, rightPanel)
}

func (m Model) renderSearchResults(width, height int) string {
	if m.plPick != nil {
		return m.renderPlPicker(width, height)
	}
	switch m.activePage {
	case PageFavorites:
		return m.renderFavorites(width, height)
	case PageLibrary:
		return m.renderLibrary(width, height)
	case PageHistory:
		return m.renderHistory(width, height)
	case PageDownloads:
		return m.renderDownloadQueue(width, height)
	case PagePlaylists:
		return m.renderPlaylists(width, height)
	}
	return m.renderStreamList(width, height)
}

func (m Model) clearCover() string {
	if coverart.KittySupported() {
		return coverart.KittyClear()
	}
	return ""
}

func (m Model) renderStreamList(width, height int) string {
	if m.isLoadingAlbum || m.isLoadingArtist {
		what := m.browseLoadingName
		if what == "" {
			what = "album"
			if m.isLoadingArtist {
				what = "artist"
			}
		}
		return styleEmpty.Width(width - 2).Height(height).Render(
			m.spinner() + "  Loading " + what + "…")
	}
	if m.streamShowsTracks() {
		return m.renderAlbumTracks(width, height)
	}
	if m.albumMode {
		return m.renderAlbums(width, height)
	}
	if m.isSearching {
		return styleEmpty.Width(width - 2).Height(height).Render(
			m.spinner() + "  Searching…",
		)
	}
	if len(m.results) == 0 {
		if m.showingRecommendations {
			if !m.recsLoaded {
				return styleEmpty.Width(width - 2).Height(height).Render(
					m.spinner() + "  Loading recommendations…",
				)
			}
			return styleEmpty.Width(width - 2).Height(height).Render(
				"Play something and recommendations will follow  ([R] retry)",
			)
		}
		return styleEmpty.Width(width - 2).Height(height).Render(
			"No results",
		)
	}

	var lines []string
	maxItems := max((height-1)/2, 1)
	start := m.searchOffset
	end := min(start+maxItems, len(m.results))

	for i := start; i < end; i++ {
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.searchCursor
		lines = append(lines, m.formatResultRow(i, m.results[i], width-2, isSelected))
	}

	if ind := scrollIndicator(start, len(m.results)-end, m.searchCursor+1, len(m.results)); ind != "" {
		lines = append(lines, ind)
	}

	result := strings.Join(lines, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) vizBars() int {
	avail := (m.width-2)/2 - 4
	n := max(avail/3, 4)
	if n > 128 {
		n = 128
	}
	return n
}

func coverFitCells(img image.Image, maxCols, maxRows int) (cols, rows int) {
	if img == nil || maxCols < 1 || maxRows < 1 {
		return 0, 0
	}
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return 0, 0
	}
	ratio := float64(b.Dy()) / float64(b.Dx())
	rows = maxRows
	cols = int(float64(rows)*coverart.CellAspect/ratio + 0.5)
	if cols > maxCols {
		cols = maxCols
		rows = min(int(float64(cols)*ratio/coverart.CellAspect+0.5), maxRows)
	}
	if cols < 1 || rows < 1 {
		return 0, 0
	}
	return cols, rows
}

func (m Model) displayPosition() float64 {
	pos := m.position
	if m.playerState == player.StatePlaying {
		elapsed := time.Since(m.lastPositionAt).Seconds()
		if elapsed < 1.0 && elapsed >= 0 {
			pos = m.lastPosition + elapsed
			if m.duration > 0 && pos > m.duration {
				pos = m.duration
			}
		}
	}
	return pos
}

func (m Model) npPanelTitle() string {
	return "VISUALIZER" + m.hints("  "+styleKeyHint.Render("[v]")+" hide")
}

func (m Model) renderNowPlayingPanel(width, height int) string {
	rows := m.renderSpectrum(max(1, width-2), height)
	return padPanel(strings.Join(rows, "\n"), width, height)
}

type artRenderCache struct {
	key   string
	lines []string
}

var coverRender, albumArtRender artRenderCache

var kittyResident = map[int]string{}

func renderArtBlock(img image.Image, url string, cols, rows, height, sendN, kittyID int, cache *artRenderCache) []string {
	if cols < 1 || rows < 1 {
		return nil
	}
	top := max(0, (height-rows)/2)
	out := make([]string, 0, height)
	for range top {
		out = append(out, "")
	}

	if coverart.KittySupported() {
		esc := ""
		key := fmt.Sprintf("%s|%d|%d", url, cols, rows)
		if sendN > 0 || kittyResident[kittyID] != key {
			if t, err := coverart.KittyTransmitCached(img, url, cols, rows, kittyID); err == nil {
				esc = t
				kittyResident[kittyID] = key
			}
		}
		esc += coverart.KittyDisplayID(cols, rows, kittyID)
		out = append(out, esc+coverart.Blank(cols))
		for i := 1; i < rows; i++ {
			out = append(out, coverart.Blank(cols))
		}
		return out
	}

	key := fmt.Sprintf("blocks|%s|%d|%d", url, cols, rows)
	if cache.key != key {
		lines := make([]string, 0, rows)
		for _, row := range coverart.Grid(img, cols, rows) {
			var b strings.Builder
			for _, c := range row {
				b.WriteString(lipgloss.NewStyle().
					Foreground(lipgloss.Color(c.Top.Hex())).
					Background(lipgloss.Color(c.Bottom.Hex())).
					Render(coverart.HalfBlock))
			}
			lines = append(lines, b.String())
		}
		cache.key, cache.lines = key, lines
	}
	return append(out, cache.lines...)
}

func (m Model) renderCoverBlock(cols, rows, height int) []string {
	if cols < 1 || rows < 1 {
		msg := ""
		switch {
		case m.coverErr != "":
			msg = "no art"
		case m.coverLoading:
			msg = m.spinner()
		}
		if msg == "" {
			return nil
		}
		return []string{styleTextDim.Render(msg)}
	}
	return renderArtBlock(m.coverImg, m.coverURL, cols, rows, height, m.coverSendN, coverart.CoverImageID, &coverRender)
}

func (m Model) clearCoverImage() string {
	if !coverart.KittySupported() {
		return ""
	}
	esc := ""
	if m.coverClearN > 0 {
		esc += coverart.KittyClear()
		delete(kittyResident, coverart.CoverImageID)
	}
	if m.albumArtClearN > 0 {
		esc += coverart.KittyClearID(coverart.AlbumImageID)
		delete(kittyResident, coverart.AlbumImageID)
	}
	return esc
}

func (m Model) activeLyricLine() int {
	if !m.lyricsSynced {
		return -1
	}
	pos := m.displayPosition()
	idx := -1
	for i, ln := range m.lyricLines {
		if ln.Time <= pos+0.05 {
			idx = i
		} else {
			break
		}
	}
	return idx
}

func (m Model) renderLyricsPane(width, height int) []string {
	if width < 4 || height < 1 {
		return nil
	}
	switch {
	case m.lyricsLoading:
		return []string{styleTextDim.Render(truncate(m.spinner()+"  Loading lyrics…", width))}
	case m.lyricsErr != "":
		return []string{styleTextDim.Render(truncate(m.lyricsErr, width))}
	case len(m.lyricLines) == 0:
		msg := "No lyrics found"
		if m.lyricsTrackID == "" {
			msg = "Play a track to see its lyrics"
		}
		return []string{styleTextDim.Render(truncate(msg, width))}
	}

	active := m.activeLyricLine()
	listH := height
	if len(m.lyricLines) > height {
		listH = height - 1
	}
	offset := m.lyricsOffset
	if m.lyricsFollow && active >= 0 {
		offset = active - listH/3
	}
	offset = max(0, min(offset, max(0, len(m.lyricLines)-listH)))

	rows := make([]string, 0, height)
	for i := offset; i < min(offset+listH, len(m.lyricLines)); i++ {
		ln := m.lyricLines[i]
		text := truncate(strings.TrimSpace(ln.Text), width)
		switch {
		case text == "":
			rows = append(rows, "")
		case i == active:
			rows = append(rows, styleNowTitle.Render(text))
		default:
			rows = append(rows, styleTextDim.Render(text))
		}
	}
	if len(m.lyricLines) > height {
		pos := active + 1
		if pos < 1 {
			pos = offset + 1
		}
		if ind := scrollIndicator(offset, len(m.lyricLines)-(offset+listH), pos, len(m.lyricLines)); ind != "" {
			rows = append(rows, truncate(ind, width))
		}
	}
	return rows
}

func (m Model) renderSpectrum(width, height int) []string {
	if width < 4 || height < 1 {
		return nil
	}
	frame := m.vizFrame
	if len(frame) == 0 {
		msg := m.spinner() + "  Listening…"
		if m.viz == nil {
			msg = "spectrum off"
		}
		return []string{styleTextDim.Render(truncate(msg, width))}
	}

	n := len(frame)
	heights := make([]int, n)
	for i, val := range frame {
		heights[i] = max(0, min(val*height/100, height))
	}

	edge := func(i int) int { return i * width / n }

	rows := make([]string, 0, height)
	for row := range height {
		remaining := height - row
		var b strings.Builder
		for i := range n {
			span := edge(i+1) - edge(i)
			if span < 1 {
				continue
			}
			fill := span
			if i < n-1 {
				fill = max(1, span-1)
			}
			gap := span - fill
			if heights[i] >= remaining {
				style := styleVizLow
				switch {
				case remaining > height*2/3:
					style = styleVizHigh
				case remaining > height/3:
					style = styleVizMid
				}
				b.WriteString(style.Render(strings.Repeat("█", fill)))
			} else {
				b.WriteString(strings.Repeat(" ", fill))
			}
			b.WriteString(strings.Repeat(" ", gap))
		}
		rows = append(rows, b.String())
	}
	return rows
}

func (m Model) browseStrip(rowW int, tracks []search.Result) []string {
	if m.openAlbum == nil && m.openArtist == nil {
		return nil
	}
	total := 0
	for _, r := range tracks {
		total += r.Duration
	}
	heading, stats := "", ""
	if m.openAlbum != nil {
		heading = m.openAlbum.Title
		stats = m.openAlbum.Artist
		if m.openAlbum.Year != "" {
			stats += " · " + m.openAlbum.Year
		}
	} else {
		heading = m.openArtist.Name
		stats = fmt.Sprintf("%d releases", len(m.openArtist.Albums))
		if m.openArtist.Subscribers != "" {
			stats = m.openArtist.Subscribers + " subscribers · " + stats
		}
	}

	artH := albumStripRows - 1
	artCols, artRows := coverFitCells(m.albumArtImg, albumArtSlotCols, artH)
	art := renderArtBlock(m.albumArtImg, m.albumArtURL, artCols, artRows, artH,
		m.albumArtSendN, coverart.AlbumImageID, &albumArtRender)
	inset := 0
	if artCols > 0 {
		inset = artCols + 2
	}
	textW := max(4, rowW-inset)

	var third string
	switch {
	case m.openArtist != nil && m.openAlbum == nil && m.artistShowsAlbums:
		third = fmt.Sprintf("%d releases · [A] top songs · [esc] back", len(m.openArtist.Albums))
	default:
		trackWord := "tracks"
		if len(tracks) == 1 {
			trackWord = "track"
		}
		onArtistSongs := m.openArtist != nil && m.openAlbum == nil
		if onArtistSongs {
			trackWord = "top " + trackWord
		}
		third = fmt.Sprintf("%d %s · %s", len(tracks), trackWord, formatTotalDuration(total))
		switch {
		case onArtistSongs:
			third = fmt.Sprintf("%d %s", len(tracks), trackWord)
			third += "  ·  [A] releases · [esc] back"
		case m.openArtist != nil:
			third += "  ·  [a] queue all songs · [esc] releases"
		default:
			third += "  ·  [a] queue all songs · [esc] back"
		}
	}
	if hint := m.savedHint(); hint != "" {
		third += " · " + hint
	}

	strip := []string{
		styleNowTitle.Render(truncate(heading, textW)),
		styleTextDim.Render(truncate(stats, textW)),
		styleTextDim.Render(truncate(third, textW)),
		"",
		"",
	}
	out := make([]string, 0, len(strip))
	for i := range strip {
		if inset == 0 {
			out = append(out, strip[i])
			continue
		}
		a := ""
		if i < len(art) {
			a = art[i]
		}
		if pad := inset - 2 - lipgloss.Width(a); pad > 0 {
			a += strings.Repeat(" ", pad)
		}
		out = append(out, a+"  "+strip[i])
	}
	return out
}

func (m Model) emptyBrowseList(width, height int, msg string) string {
	rowW := max(1, width-2)
	head := m.browseStrip(rowW, nil)
	if len(head) == 0 {
		return styleEmpty.Width(rowW).Height(height).Render(msg)
	}
	lines := append(head, styleEmpty.Width(rowW).Render(msg))
	return strings.Join(lines, "\n")
}

func (m Model) renderAlbums(width, height int) string {
	if m.isSearching {
		return styleEmpty.Width(width - 2).Height(height).Render(m.spinner() + "  Searching albums…")
	}
	if len(m.streamAlbums()) == 0 {
		return m.emptyBrowseList(width, height, "No release matches that")
	}

	rowW := max(1, width-2)
	var lines []string
	head := m.browseStrip(rowW, nil)
	lines = append(lines, head...)
	maxItems := max((height-1-len(head))/2, 1)
	start := m.searchOffset
	albums := m.streamAlbums()
	end := min(start+maxItems, len(albums))

	for i := start; i < end; i++ {
		a := albums[i]
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.searchCursor
		prefix := fmt.Sprintf("%d. ", i+1)
		title := truncate(a.Title, max(4, rowW-lipgloss.Width(prefix)-2))

		artist := a.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		leftInfo := "   " + artist
		rightInfo := a.Year
		maxLeft := rowW - lipgloss.Width(rightInfo) - 2
		if maxLeft > 3 {
			leftInfo = truncate(leftInfo, maxLeft)
		}
		spacing := max(1, rowW-lipgloss.Width(leftInfo)-lipgloss.Width(rightInfo))
		info := leftInfo + strings.Repeat(" ", spacing) + rightInfo
		lines = append(lines, renderListItemBlock(prefix+title, info, isSelected, false, rowW))
	}

	if ind := scrollIndicator(start, len(albums)-end, m.searchCursor+1, len(albums)); ind != "" {
		lines = append(lines, ind)
	}
	return padPanel(strings.Join(lines, "\n"), width, height)
}

func (m Model) renderAlbumTracks(width, height int) string {
	tracks := m.streamTracks()
	if len(tracks) == 0 {
		msg := "This album has no playable tracks"
		if m.openArtist != nil && m.openAlbum == nil {
			msg = "No song matches that"
			if m.artistFilter() == "" {
				msg = "No songs listed for this artist"
			}
		}
		return m.emptyBrowseList(width, height, msg)
	}

	rowW := max(1, width-2)
	var lines []string

	if head := m.browseStrip(rowW, tracks); len(head) > 0 {
		lines = append(lines, head...)
	}

	maxItems := max(height-albumStripRows-1, 1)
	start := m.searchOffset
	end := min(start+maxItems, len(tracks))

	numW := len(fmt.Sprintf("%d", len(tracks)))
	for i := start; i < end; i++ {
		r := tracks[i]
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.searchCursor
		prefix := fmt.Sprintf("%0*d. ", numW, i+1)
		heart := ""
		if m.favoriteSet[r.ID] {
			heart = "♥ "
		}
		right := heart + formatDuration(r.Duration)
		if r.Plays != "" && rowW >= 60 {
			right = heart + r.Plays + "   " + formatDuration(r.Duration)
		}

		title := r.Title
		var byline string
		owner := ""
		switch {
		case m.openAlbum != nil:
			owner = m.openAlbum.Artist
		case m.openArtist != nil:
			owner = m.openArtist.Name
		}
		if r.Uploader != "" && r.Uploader != owner {
			byline = " · " + r.Uploader
		}
		maxTitle := rowW - lipgloss.Width(prefix) - lipgloss.Width(right) - 2 - lipgloss.Width(byline)
		if maxTitle > 3 {
			title = truncate(title, maxTitle)
		}
		lines = append(lines, renderAlbumTrackLine(prefix, title, byline, right, isSelected, rowW))
	}

	if ind := scrollIndicator(start, len(tracks)-end, m.searchCursor+1, len(tracks)); ind != "" {
		lines = append(lines, ind)
	}
	return padPanel(strings.Join(lines, "\n"), width, height)
}

func boxTitled(title string, borderColor lipgloss.TerminalColor, content string, panelWidth, contentH int) string {
	bs := lipgloss.NewStyle().Foreground(borderColor)
	fill := max(panelWidth-lipgloss.Width(title)-3, 0)
	var b strings.Builder
	b.WriteString(bs.Render("╭─ "))
	b.WriteString(title)
	b.WriteString(bs.Render(" " + strings.Repeat("─", fill) + "╮"))

	side := bs.Render("│")
	lines := strings.Split(content, "\n")
	for i := range contentH {
		line := ""
		if i < len(lines) {
			line = truncate(lines[i], panelWidth)
		}
		if pad := panelWidth - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		b.WriteString("\n" + side + line + side)
	}
	b.WriteString("\n" + bs.Render("╰"+strings.Repeat("─", panelWidth)+"╯"))
	return b.String()
}

func renderAlbumTrackLine(prefix, title, byline, right string, isSelected bool, width int) string {
	titleStyle := lipgloss.NewStyle().Foreground(colorText)
	byStyle := lipgloss.NewStyle().Foreground(colorTextDim)
	rightStyle := lipgloss.NewStyle().Foreground(colorTextDim)
	gapStyle := lipgloss.NewStyle()
	var bg lipgloss.Style
	if isSelected {
		bg = lipgloss.NewStyle().Background(colorAccent).Width(width)
		titleStyle = lipgloss.NewStyle().Foreground(colorOnAccent).Background(colorAccent).Bold(true)
		byStyle = lipgloss.NewStyle().Foreground(colorOnAccent).Background(colorAccent)
		rightStyle = byStyle
		gapStyle = lipgloss.NewStyle().Background(colorAccent)
	} else {
		bg = lipgloss.NewStyle().Width(width)
	}
	left := titleStyle.Render(prefix+title) + byStyle.Render(byline)
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return bg.Render(truncate(left+gapStyle.Render(strings.Repeat(" ", gap))+rightStyle.Render(right), width))
}

func indentBlock(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = " " + line
	}
	return strings.Join(lines, "\n")
}

func padPanel(s string, width, height int) string {
	paddedW := max(1, width-2)
	out := padToWidth(s, paddedW)
	if cnt := strings.Count(out, "\n") + 1; cnt < height {
		out += "\n" + strings.Join(make([]string, height-cnt), "\n"+strings.Repeat(" ", paddedW))
	}
	return out
}

func (m Model) renderLibrary(width, height int) string {
	tracks := m.filteredLibrary()
	if len(tracks) == 0 {
		if !m.libraryLoaded {
			return styleEmpty.Width(width - 2).Height(height).Render(
				m.spinner() + "  Scanning library…",
			)
		}
		if m.searchInput.Value() != "" {
			return styleEmpty.Width(width - 2).Height(height).Render(
				"No tracks match \"" + m.searchInput.Value() + "\"",
			)
		}
		return styleEmpty.Width(width - 2).Height(height).Render(
			"Nothing here yet — download something, or add your music folders in Settings",
		)
	}

	rowW := max(1, width-2)
	var lines []string
	maxItems := max((height-1)/2, 1)
	start := m.libraryOffset
	end := min(start+maxItems, len(tracks))

	for i := start; i < end; i++ {
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.libraryCursor
		t := tracks[i]
		prefix := fmt.Sprintf("%d. ", i+1)
		title := t.Title
		maxTitle := rowW - lipgloss.Width(prefix) - 2
		if maxTitle > 3 {
			title = truncate(title, maxTitle)
		}
		line := prefix + title

		artist := t.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		dur := t.Duration
		if dur == "" {
			dur = "0:00"
		}
		leftInfo := " ✓ " + artist + "  " + styleTextDim.Render(filepath.Base(filepath.Dir(t.FilePath))+"/")
		heart := ""
		if m.favoriteSet[t.ID] {
			heart = "♥  "
		}
		rightInfo := heart + dur
		maxLeft := rowW - lipgloss.Width(rightInfo) - 2
		if maxLeft > 3 {
			leftInfo = truncate(leftInfo, maxLeft)
		}
		spacing := max(rowW-lipgloss.Width(leftInfo)-lipgloss.Width(rightInfo), 1)
		info := leftInfo + strings.Repeat(" ", spacing) + rightInfo

		lines = append(lines, renderListItemBlock(line, info, isSelected, false, rowW))
	}

	if ind := scrollIndicator(start, len(tracks)-end, m.libraryCursor+1, len(tracks)); ind != "" {
		lines = append(lines, ind)
	}

	result := strings.Join(lines, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) renderFavorites(width, height int) string {
	tabs := m.favTabsLine(max(1, width-2))
	height = max(1, height-1)
	var body string
	if m.favTab != favSongs {
		body = m.renderSaved(width, height)
	} else {
		body = m.renderFavoriteSongs(width, height)
	}
	return padToWidth(tabs, max(1, width-2)) + "\n" + body
}

func (m Model) renderFavoriteSongs(width, height int) string {
	tracks := m.favorites
	if len(tracks) == 0 {
		return styleEmpty.Width(width - 2).Height(height).Render(
			"No favorites yet — press f on any track",
		)
	}

	rowW := max(1, width-2)
	var lines []string
	maxItems := max((height-1)/2, 1)
	start := m.favOffset
	end := min(start+maxItems, len(tracks))

	for i := start; i < end; i++ {
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.favCursor
		t := tracks[i]
		prefix := fmt.Sprintf("%d. ", i+1)
		title := t.Title
		maxTitle := rowW - lipgloss.Width(prefix) - 2
		if maxTitle > 3 {
			title = truncate(title, maxTitle)
		}
		line := prefix + title

		artist := t.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		dur := t.Duration
		if dur == "" {
			dur = "0:00"
		}
		leftInfo := "   " + artist
		rightInfo := "♥  " + dur
		maxLeft := rowW - lipgloss.Width(rightInfo) - 2
		if maxLeft > 3 {
			leftInfo = truncate(leftInfo, maxLeft)
		}
		spacing := max(rowW-lipgloss.Width(leftInfo)-lipgloss.Width(rightInfo), 1)
		info := leftInfo + strings.Repeat(" ", spacing) + rightInfo

		lines = append(lines, renderListItemBlock(line, info, isSelected, false, rowW))
	}

	if ind := scrollIndicator(start, len(tracks)-end, m.favCursor+1, len(tracks)); ind != "" {
		lines = append(lines, ind)
	}

	result := strings.Join(lines, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) renderHistory(width, height int) string {
	entries := m.history
	if len(entries) == 0 {
		if !m.historyLoaded {
			return styleEmpty.Width(width - 2).Height(height).Render(
				m.spinner() + "  Loading history…",
			)
		}
		return styleEmpty.Width(width - 2).Height(height).Render(
			"No history yet — play some tracks!",
		)
	}

	rowW := max(1, width-2)
	var lines []string
	maxItems := max((height-1)/2, 1)
	start := m.historyOffset
	end := min(start+maxItems, len(entries))

	for i := start; i < end; i++ {
		isSelected := !m.searchFocused && m.activePanel == PanelSearch && i == m.historyCursor
		e := entries[i]

		prefix := fmt.Sprintf("%d. ", i+1)
		title := e.Title
		maxTitle := rowW - lipgloss.Width(prefix) - 2
		if maxTitle > 3 {
			title = truncate(title, maxTitle)
		}
		line := prefix + title

		artist := e.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		timeAgo := relativeTime(e.PlayedAt)
		leftInfo := "   " + artist
		maxLeft := rowW - lipgloss.Width(timeAgo) - 2
		if maxLeft > 3 {
			leftInfo = truncate(leftInfo, maxLeft)
		}
		spacing := max(rowW-lipgloss.Width(leftInfo)-lipgloss.Width(timeAgo), 1)
		info := leftInfo + strings.Repeat(" ", spacing) + timeAgo

		lines = append(lines, renderListItemBlock(line, info, isSelected, false, rowW))
	}

	if ind := scrollIndicator(start, len(entries)-end, m.historyCursor+1, len(entries)); ind != "" {
		lines = append(lines, ind)
	}

	result := strings.Join(lines, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) formatResultRow(idx int, r search.Result, width int, isSelected bool) string {
	title := r.Title
	artist := r.Uploader
	dur := formatDuration(r.Duration)

	prefix := fmt.Sprintf("%d. ", idx+1)
	maxTitle := width - lipgloss.Width(prefix)
	if maxTitle > 3 {
		title = truncate(title, maxTitle)
	}
	line := prefix + title

	leftInfo := "   " + artist
	heart := ""
	if m.favoriteSet[r.ID] {
		heart = "♥  "
	}
	rightInfo := heart + dur
	maxLeft := width - lipgloss.Width(rightInfo) - 2
	if maxLeft > 3 {
		leftInfo = truncate(leftInfo, maxLeft)
	}

	spacing := max(width-lipgloss.Width(leftInfo)-lipgloss.Width(rightInfo), 1)
	info := leftInfo + strings.Repeat(" ", spacing) + rightInfo

	return renderListItemBlock(line, info, isSelected, false, width)
}

func (m Model) renderQueue(width, height int) string {
	tracks := m.queue.Tracks()
	if len(tracks) == 0 {
		return styleEmpty.Width(width - 2).Height(height).Render(
			"Queue is empty",
		)
	}

	var lines []string
	maxItems := max((height-1)/2, 1)
	order, live := m.queueOrder()
	start := m.queueOffset
	end := min(start+maxItems, len(order))

	for pos := start; pos < end; pos++ {
		lines = append(lines, m.formatQueueRow(pos, live, tracks[order[pos]], width-2))
	}

	if ind := scrollIndicator(start, len(tracks)-end, m.queueCursor+1, len(tracks)); ind != "" {
		lines = append(lines, ind)
	}

	result := strings.Join(lines, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) formatQueueRow(pos, live int, t queue.Track, width int) string {
	isPlaying := pos == 0 && m.queue.CurrentIndex() >= 0
	played := pos >= live

	var prefix string
	switch {
	case isPlaying:
		prefix = "▶ "
	case played:
		prefix = "  · "
	case m.queue.CurrentIndex() >= 0:
		prefix = fmt.Sprintf("  %d. ", pos)
	default:
		prefix = fmt.Sprintf("  %d. ", pos+1)
	}
	maxTitle := width - lipgloss.Width(prefix)
	title := t.Title
	if maxTitle > 3 {
		title = truncate(title, maxTitle)
	}
	line := prefix + title

	slot := "   "
	if t.Downloaded {
		slot = " ✓ "
	}
	leftInfo := slot + t.Artist
	heart := ""
	if m.favoriteSet[t.ID] {
		heart = "♥  "
	}
	rightInfo := heart + t.Duration
	maxLeft := width - lipgloss.Width(rightInfo) - 2
	if maxLeft > 3 {
		leftInfo = truncate(leftInfo, maxLeft)
	}

	spacing := max(width-lipgloss.Width(leftInfo)-lipgloss.Width(rightInfo), 1)
	info := leftInfo + strings.Repeat(" ", spacing) + rightInfo

	isSelected := m.activePanel == PanelQueue && pos == m.queueCursor
	row := renderListItemBlock(line, info, isSelected, isPlaying, width)
	if played && !isSelected {
		row = lipgloss.NewStyle().Faint(true).Render(row)
	}
	return row
}

func renderListItemBlock(line, info string, isSelected, isPlaying bool, width int) string {
	var bgStyle lipgloss.Style
	var titleStyle lipgloss.Style
	var infoStyle lipgloss.Style

	if isSelected {
		bgStyle = lipgloss.NewStyle().Background(colorAccent).Width(width)
		titleStyle = lipgloss.NewStyle().Foreground(colorOnAccent).Bold(true)
		infoStyle = lipgloss.NewStyle().Foreground(colorOnAccent)
	} else {
		bgStyle = lipgloss.NewStyle().Width(width)
		if isPlaying {
			titleStyle = lipgloss.NewStyle().Foreground(colorPlaying).Bold(true)
		} else {
			titleStyle = lipgloss.NewStyle().Foreground(colorText)
		}
		infoStyle = lipgloss.NewStyle().Foreground(colorTextDim)
	}

	return bgStyle.Render(truncate(titleStyle.Render(line), width) + "\n" + truncate(infoStyle.Render(info), width))
}

func (m Model) renderDownloadQueue(width, height int) string {
	if m.downloader == nil {
		return styleEmpty.Width(width - 2).Height(height).Render(
			"No downloads",
		)
	}
	jobs := m.downloader.Jobs()
	if len(jobs) == 0 {
		return styleEmpty.Width(width - 2).Height(height).Render(
			"No downloads",
		)
	}

	var sections []string

	for _, j := range jobs {
		if j.Status != downloader.StatusDownloading {
			continue
		}
		var line string
		if j.Progress > 0 {
			bar := renderProgressBar(j.Progress, max(10, width-20))
			line = fmt.Sprintf("⬇ %s  %s  %.0f%%",
				truncate(j.Title, max(1, width-25)),
				bar,
				j.Progress,
			)
		} else {
			line = fmt.Sprintf("⬇ %s  %s  Starting…",
				truncate(j.Title, max(1, width-25)),
				m.spinner(),
			)
		}
		sections = append(sections, styleDownloadLabel.Render(line))
	}

	pendingHeader := false
	for _, j := range jobs {
		if j.Status != downloader.StatusPending {
			continue
		}
		if !pendingHeader {
			sections = append(sections, stylePanelTitle.Render("Pending"))
			pendingHeader = true
		}
		line := fmt.Sprintf("  ⏳ %s", truncate(j.Title, max(1, width-10)))
		sections = append(sections, styleTextDim.Render(line))
	}

	doneHeader := false
	for _, j := range jobs {
		if j.Status != downloader.StatusDone && j.Status != downloader.StatusSkipped {
			continue
		}
		if !doneHeader {
			sections = append(sections, stylePanelTitle.Render("Completed"))
			doneHeader = true
		}
		line := fmt.Sprintf("  ✓ %s", truncate(j.Title, max(1, width-10)))
		sections = append(sections, styleDoneLabel.Render(line))
	}

	failHeader := false
	for _, j := range jobs {
		if j.Status != downloader.StatusFailed {
			continue
		}
		if !failHeader {
			sections = append(sections, stylePanelTitle.Render("Failed"))
			failHeader = true
		}
		errStr := ""
		if j.Err != nil {
			errStr = j.Err.Error()
		}
		line := fmt.Sprintf("  ✗ %s", truncate(j.Title, max(1, width-10)))
		if errStr != "" {
			line += " — " + truncate(errStr, max(1, width-20))
		}
		sections = append(sections, styleErrorLabel.Render(line))
	}

	result := strings.Join(sections, "\n")
	paddedW := max(1, width-2)
	result = padToWidth(result, paddedW)
	if cnt := strings.Count(result, "\n") + 1; cnt < height {
		result += "\n" + strings.Join(
			make([]string, height-cnt),
			"\n"+strings.Repeat(" ", paddedW),
		)
	}
	return result
}

func (m Model) settingsRow(idx, innerW int) []string {
	def := settingDefs[idx]
	cursor := "  "
	if idx == m.settingsCursor && !m.settingsEditField {
		cursor = "▶ "
	}
	label := styleSettingsLabel.Render(truncate(cursor+def.label, innerW))
	value := styleSettingsValue.Render(truncate(def.value(&m), innerW))

	if def.openBtn && !m.settingsEditField {
		value += "  " + styleSettingsOpenBtn.Render("[Open]")
	}
	if m.settingsEditField && idx == m.settingsCursor {
		value = styleSettingsValue.Render(m.settingsEditInput.View())
	}

	out := []string{
		truncate(label, innerW),
		truncate("  "+value, innerW),
	}
	wrapped := styleSettingsDesc.Width(innerW).Render(def.desc(&m))
	for l := range strings.SplitSeq(wrapped, "\n") {
		out = append(out, truncate(l, innerW))
	}
	return append(out, "")
}

func (m Model) settingsFit(innerW, contentH int) int {
	used, end := 0, m.settingsOffset
	for end < len(settingDefs) {
		h := len(m.settingsRow(end, innerW))
		if used+h > contentH && end > m.settingsOffset {
			break
		}
		used += h
		end++
	}
	if end == m.settingsOffset && end < len(settingDefs) {
		end++
	}
	return end
}

func (m Model) renderSettingsList(panelWidth, panelHeight int) string {
	var lines []string

	innerW := max(1, panelWidth-2)
	offset := m.settingsOffset
	end := m.settingsFit(innerW, panelHeight-2)

	for idx := offset; idx < end; idx++ {
		lines = append(lines, m.settingsRow(idx, innerW)...)
	}

	if end < len(settingDefs) {
		lines = append(lines, truncate(styleSettingsDesc.Render("  ↓ more items below"), innerW))
	} else if offset > 0 {
		lines = append(lines, truncate(styleSettingsDesc.Render("  ↑ more items above"), innerW))
	}

	for l := range strings.SplitSeq(styleSettingsDesc.Width(innerW).
		Render("↑↓ navigate · Enter toggle/edit · Esc cancel edit"), "\n") {
		lines = append(lines, truncate(l, innerW))
	}

	result := strings.Join(lines, "\n")
	result = padToWidth(result, innerW)
	contentLines := strings.Split(result, "\n")
	if len(contentLines) > panelHeight {
		contentLines = contentLines[:panelHeight]
	}
	if cnt := len(contentLines); cnt < panelHeight {
		contentLines = append(contentLines, make([]string, panelHeight-cnt)...)
		for i := cnt; i < panelHeight; i++ {
			contentLines[i] = strings.Repeat(" ", innerW)
		}
	}
	return strings.Join(contentLines, "\n")
}

func boolStr(v bool) string {
	if v {
		return styleSettingsBoolOn.Render("● ON")
	}
	return styleSettingsBoolOff.Render("○ OFF")
}

func padToWidth(s string, width int) string {
	if width <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if w := lipgloss.Width(line); w < width {
			lines[i] = line + strings.Repeat(" ", width-w)
		}
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, maxLen int) string {
	if maxLen < 1 {
		return ""
	}
	if lipgloss.Width(s) <= maxLen {
		return s
	}
	return ansi.Truncate(s, maxLen, "…")
}

var styleTextDim lipgloss.Style

func (m Model) renderPlayerBar() string {
	clear := m.clearCoverImage()

	fullW := m.width - 6
	innerW := fullW
	if m.playerCoverSlot() {
		innerW -= playerCoverCols + 2
	}

	nowPlayingIdx := m.queue.CurrentIndex()
	tracks := m.queue.Tracks()

	var nowPlaying, albumRow string
	if !m.playerCoverSlot() || nowPlayingIdx >= len(tracks) {
		msg := "Ready — search and add tracks"
		if m.queue.Len() > 0 {
			msg = "Playback finished"
		}
		nowPlaying = lipgloss.JoinHorizontal(lipgloss.Left,
			styleTime.Render("⏹"),
			"  ",
			styleTime.Render(msg),
		)
	} else {
		t := tracks[nowPlayingIdx]
		trackLabel := t.Title + " — " + t.Artist
		if innerW > 5 {
			trackLabel = truncate(trackLabel, innerW)
		}
		nowPlaying = lipgloss.JoinHorizontal(lipgloss.Left,
			styleNowIndicator.Render("▶"),
			"  ",
			styleNowTitle.Render(trackLabel),
		)
		if next, ok := m.queue.PeekNext(); ok {
			upNext := "⏭ " + next.Title
			avail := innerW - lipgloss.Width(nowPlaying) - 4
			if avail >= 12 {
				upNext = truncate(upNext, avail)
				gapN := innerW - lipgloss.Width(nowPlaying) - lipgloss.Width(upNext)
				if gapN > 0 {
					nowPlaying = lipgloss.JoinHorizontal(lipgloss.Left,
						nowPlaying,
						strings.Repeat(" ", gapN),
						styleTextDim.Render(upNext),
					)
				}
			}
		}
		if name := albumLabel(t.Album); name != "" {
			albumRow = styleTextDim.Render(truncate("○ "+name, innerW))
		}
	}

	l := m.playerRowLayout()

	rows := []string{
		truncate(nowPlaying, max(1, innerW)),
		truncate(albumRow, max(1, innerW)),
		truncate(l.controlsRow, max(1, innerW)),
		truncate(l.progressRow, max(1, innerW)),
	}

	var content string
	if m.playerCoverSlot() {
		cover := m.renderCoverBlock(m.playerCoverFit())
		lines := make([]string, 4)
		for i := range 4 {
			c := ""
			if i < len(cover) {
				c = cover[i]
			}
			pad := playerCoverCols - lipgloss.Width(c)
			if pad > 0 {
				c += strings.Repeat(" ", pad)
			}
			lines[i] = c + "  " + rows[i]
		}
		content = strings.Join(lines, "\n")
	} else {
		content = strings.Join(rows, "\n")
	}

	boxStyle := stylePlayerBox
	if m.playerState != player.StatePlaying {
		boxStyle = stylePlayerBoxStopped
	}

	return clear + boxStyle.Render(content)
}

func (m Model) playerCoverFit() (cols, rows, height int) {
	c, r := coverFitCells(m.coverImg, playerCoverCols, 4)
	return c, r, 4
}

func (m Model) renderHelpBar() string {
	width := max(m.width, 10)

	margin := 2
	innerWidth := width - 2*margin

	mark := styleLogo.Render("ytmgo") + " "
	var left string
	switch m.updateAvailable {
	case "":
		left = mark + styleVersion.Render(ver.Version)
	case "latest":
		left = mark + styleVersion.Render(ver.Version+" — up to date")
	default:
		left = mark + styleUpdateAvail.Render("⬆  Update "+ver.Version+" → "+m.updateAvailable+" — press U")
	}

	bindings := Keys.ShortHelp()
	var parts []string
	for _, b := range bindings {
		key := styleHelpKey.Render(b.Help().Key)
		desc := styleHelp.Render(b.Help().Desc)
		parts = append(parts, fmt.Sprintf("%s %s", key, desc))
	}
	right := styleHelp.Render(strings.Join(parts, "  •  "))

	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(right)
	gap := max(innerWidth-leftW-rightW, 1)
	return truncate(strings.Repeat(" ", margin)+left+strings.Repeat(" ", gap)+right+strings.Repeat(" ", margin), m.width)
}

func (m Model) renderStatus() string {
	if m.err != nil {
		return truncate(styleStatusErr.Render("✗ Error: "+m.err.Error()), m.width)
	}
	if m.isConfirming() && m.confirmAction == confirmDeleteTrack {
		return truncate(m.statusMessage, m.width)
	}
	if m.statusMessage != "" {
		return truncate(styleStatus.Render("● "+m.statusMessage), m.width)
	}
	if m.settings.ShowQuotes {
		return truncate(styleStatusIdle.Render("▸ "+m.currentQuote), m.width)
	}
	return truncate(styleStatusIdle.Render("▸ "+m.currentTip()), m.width)
}

func (m Model) renderHelpPanel(panelWidth, panelHeight int) string {
	innerW := max(1, panelWidth-2)

	keyCol := styleHelpKey.Width(12)
	var entries []string
	for i, group := range Keys.FullHelp() {
		if i > 0 {
			entries = append(entries, "")
		}
		for _, kb := range group {
			entries = append(entries, " "+keyCol.Render(kb.Help().Key)+" "+styleHelp.Render(kb.Help().Desc))
		}
	}

	var lines []string
	if len(entries) > panelHeight && innerW >= 56 {
		colW := innerW / 2
		rows := (len(entries) + 1) / 2
		left, right := entries[:rows], entries[rows:]
		for i := range rows {
			l := truncate(left[i], colW)
			l += strings.Repeat(" ", max(0, colW-lipgloss.Width(l)))
			r := ""
			if i < len(right) {
				r = truncate(right[i], innerW-colW)
			}
			lines = append(lines, l+r)
		}
	} else {
		for _, e := range entries {
			lines = append(lines, truncate(e, innerW))
		}
	}

	result := padToWidth(strings.Join(lines, "\n"), innerW)
	out := strings.Split(result, "\n")
	if len(out) > panelHeight {
		out = out[:panelHeight]
	}
	for len(out) < panelHeight {
		out = append(out, strings.Repeat(" ", innerW))
	}
	return strings.Join(out, "\n")
}

func (m Model) queueTotalSecs() int {
	total := 0
	for _, t := range m.queue.Tracks() {
		total += t.DurationSec
	}
	return total
}

func formatTotalDuration(secs int) string {
	if secs <= 0 {
		return "0:00"
	}
	h := secs / 3600
	mnt := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, mnt, s)
	}
	return fmt.Sprintf("%d:%02d", mnt, s)
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴"}

func (m Model) spinner() string {
	return spinnerFrames[m.tickCount%len(spinnerFrames)]
}

func scrollIndicator(above, below, cursor, total int) string {
	if above <= 0 && below <= 0 {
		return ""
	}
	var parts []string
	if above > 0 {
		parts = append(parts, fmt.Sprintf("↑ %d above", above))
	}
	if below > 0 {
		parts = append(parts, fmt.Sprintf("↓ %d below", below))
	}
	txt := fmt.Sprintf("  %s  [cursor %d/%d]", strings.Join(parts, " · "), cursor, total)
	return lipgloss.NewStyle().Foreground(colorTextDim).Italic(true).PaddingLeft(1).Render(txt)
}

func relativeTime(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05Z", iso)
		if err != nil {
			return iso
		}
	}
	now := time.Now().UTC()
	diff := now.Sub(t)

	switch {
	case diff < time.Minute:
		return "just now"
	case diff < time.Hour:
		m := int(diff.Minutes())
		if m == 1 {
			return "1 min ago"
		}
		return fmt.Sprintf("%d min ago", m)
	case diff < 24*time.Hour:
		h := int(diff.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	case diff < 7*24*time.Hour:
		d := int(diff.Hours() / 24)
		if d == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", d)
	default:
		return t.Format("Jan 2")
	}
}

func formatDuration(secs int) string {
	if secs <= 0 {
		return "0:00"
	}
	m := secs / 60
	s := secs % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

func formatTime(secs float64) string {
	if secs <= 0 {
		return "00:00"
	}
	total := int(secs)
	m := total / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}
