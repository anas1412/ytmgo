package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

const pickerChromeRows = 3

func (m Model) pickerHeight() int {
	h := max(m.panelHeight()-2-pickerChromeRows, 3)
	return h
}

func (m *Model) openFolderPicker() tea.Cmd {
	fp := filepicker.New()
	fp.DirAllowed = false
	fp.FileAllowed = false
	fp.ShowHidden = false
	fp.ShowPermissions = false
	fp.ShowSize = false
	fp.AutoHeight = false
	fp.Height = m.pickerHeight()
	fp.AllowedTypes = []string{".mp3", ".m4a", ".flac", ".ogg", ".opus", ".wav"}
	fp.KeyMap.Back = key.NewBinding(key.WithKeys("h", "left", "backspace"), key.WithHelp("backspace", "up"))
	fp.Cursor = "▶"

	start, _ := os.UserHomeDir()
	if dirs := m.settings.ResolveLibraryDirs(); len(dirs) > 0 {
		if st, err := os.Stat(dirs[len(dirs)-1]); err == nil && st.IsDir() {
			start = filepath.Dir(dirs[len(dirs)-1])
		}
	}
	fp.CurrentDirectory = start

	m.folderPicker = fp
	m.pickingFolder = true
	m.setStatus("Browse to a folder and press space to add it  (esc cancels)")
	return fp.Init()
}

func (m Model) handlePickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.pickingFolder = false
		m.setStatus("Cancelled")
		return m, nil
	case " ":
		dir := m.folderPicker.CurrentDirectory
		m.pickingFolder = false
		return m, m.addLibraryFolder(dir)
	}
	var cmd tea.Cmd
	m.folderPicker, cmd = m.folderPicker.Update(msg)
	return m, cmd
}

func (m *Model) addLibraryFolder(dir string) tea.Cmd {
	dir = filepath.Clean(dir)
	if slices.Contains(m.settings.ResolveLibraryDirs(), dir) {
		m.setStatus("Already in the library: " + shortenHome(dir))
		return nil
	}
	if m.settings.LibraryDirs == "" {
		m.settings.LibraryDirs = dir
	} else {
		m.settings.LibraryDirs += ", " + dir
	}
	m.setStatus("Added " + shortenHome(dir) + " — scanning…")
	return m.libraryRescanCmd()
}

func (m *Model) removeLastLibraryFolder() tea.Cmd {
	dirs := m.settings.ResolveLibraryDirs()
	if len(dirs) == 0 {
		m.setStatus("No folders to remove")
		return nil
	}
	gone := dirs[len(dirs)-1]
	dirs = dirs[:len(dirs)-1]
	m.settings.LibraryDirs = strings.Join(dirs, ", ")
	m.setStatus("Removed " + shortenHome(gone) + " — rescanning…")
	return m.libraryRescanCmd()
}

func (m *Model) libraryRescanCmd() tea.Cmd {
	m.libraryLoaded = false
	return tea.Batch(saveSettingsCmd(m.db, m.settings),
		scanLibraryCmd(m.downloadDir(), m.settings.ResolveLibraryDirs(), m.db))
}

func (m Model) libraryFoldersLabel() string {
	dirs := m.settings.ResolveLibraryDirs()
	if len(dirs) == 0 {
		return "none — downloads only"
	}
	short := make([]string, len(dirs))
	for i, d := range dirs {
		short[i] = shortenHome(d)
	}
	return strings.Join(short, ", ")
}

func shortenHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p == home {
			return "~"
		}
		if strings.HasPrefix(p, home+string(filepath.Separator)) {
			return "~" + p[len(home):]
		}
	}
	return p
}

func (m Model) renderFolderPicker(width, height int) string {
	w := max(1, width-2)
	lines := []string{
		" " + styleNowTitle.Render(truncate(shortenHome(m.folderPicker.CurrentDirectory)+"/", w-1)),
		" " + styleTextDim.Render(truncate("space add this folder · enter open · backspace up · esc cancel", w-1)),
		"",
	}
	for l := range strings.SplitSeq(strings.TrimRight(m.folderPicker.View(), "\n"), "\n") {
		lines = append(lines, truncate(l, w))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return padToWidth(strings.Join(lines, "\n"), w)
}
