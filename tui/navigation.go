package tui

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
)

func (m *Model) focusLogs() {
	m.logsFocused = true
	m.ensureLogCursor()
	m.refreshViewport()
}

func (m *Model) ensureLogCursor() {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		m.cursorLines[m.selected] = -1
		return
	}
	if idx, ok := m.cursorLines[m.selected]; !ok || idx < 0 {
		m.cursorLines[m.selected] = len(entries) - 1
	}
}

func (m *Model) clampLogCursor(entryCount int) {
	if entryCount == 0 {
		m.cursorLines[m.selected] = -1
		return
	}
	idx := m.cursorLines[m.selected]
	if idx < 0 {
		idx = entryCount - 1
	}
	if idx >= entryCount {
		idx = entryCount - 1
	}
	m.cursorLines[m.selected] = idx
}

func (m *Model) moveLogCursor(delta int) {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		return
	}
	m.ensureLogCursor()
	idx := m.cursorLines[m.selected] + delta
	idx = max(0, min(idx, len(entries)-1))
	m.cursorLines[m.selected] = idx
	m.follow[m.selected] = idx == len(entries)-1 && !m.selection.active()
	m.refreshViewport()
	if !m.follow[m.selected] {
		m.ensureLogVisible(idx, 0, 0)
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) moveLogCursorTo(index int) {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		return
	}
	if index < 0 {
		index = len(entries) - 1
	}
	index = max(0, min(index, len(entries)-1))
	m.cursorLines[m.selected] = index
	m.follow[m.selected] = index == len(entries)-1 && !m.selection.active()
	m.refreshViewport()
	if !m.follow[m.selected] {
		m.ensureLogVisible(index, 0, 0)
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

// Scrolling belongs to the viewport, independent of the keyboard line cursor.
func (m *Model) scrollLogs(delta int) {
	m.follow[m.selected] = false
	m.viewport.SetYOffset(m.viewport.YOffset() + delta)
	if delta > 0 && m.viewport.AtBottom() && !m.selection.active() {
		m.follow[m.selected] = true
		m.cursorLines[m.selected] = len(m.visibleEntries()) - 1
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
	m.acknowledgeActivity()
}

func (m *Model) resumeFollow() {
	m.selection.clear()
	m.follow[m.selected] = true
	m.refreshViewport()
}

// ensureLogVisible translates logical log positions into visual viewport rows.
// Unlike viewport.EnsureVisible, this also works when earlier lines wrap.
func (m *Model) ensureLogVisible(line, start, end int) {
	width := m.logContentWidth()
	row := line
	if m.softWrap {
		row = 0
		lines := strings.Split(m.viewport.GetContent(), "\n")
		for i := 0; i < line && i < len(lines); i++ {
			row += max(1, (ansi.StringWidth(lines[i])+width-1)/width)
		}
		row += start / width
	} else if end > start {
		if start < m.viewport.XOffset() {
			m.viewport.SetXOffset(start)
		}
		if end > m.viewport.XOffset()+width {
			m.viewport.SetXOffset(max(0, end-width))
		}
	}
	if row < m.viewport.YOffset() {
		m.viewport.SetYOffset(row)
	} else if row >= m.viewport.YOffset()+m.viewport.Height() {
		m.viewport.SetYOffset(row - m.viewport.Height() + 1)
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m Model) logContentWidth() int {
	gutter := 1
	if newTheme(m.darkBackground).noColor {
		gutter = 2
	}
	return max(1, m.viewport.Width()-gutter)
}
