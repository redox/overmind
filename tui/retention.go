package tui

// Only the displayed stream retains a full snapshot. Inactive streams keep a
// small identity-based anchor, independent of filtering and terminal geometry.
type renderedLogView struct {
	stream  string
	entries []LogEntry
	format  logLineFormat
}

type logViewAnchor struct {
	entryID  uint64
	cell     int
	cursorID uint64
}

func entryIndex(entries []LogEntry, id uint64) int {
	if id == 0 {
		return -1
	}
	for i, entry := range entries {
		if entry.retentionID == id {
			return i
		}
	}
	return -1
}

func nearestEntryIndex(entries []LogEntry, id uint64) int {
	for i, entry := range entries {
		if entry.retentionID >= id {
			return i
		}
	}
	return max(0, len(entries)-1)
}

// Capture using the previous frame's geometry, even when the next refresh is
// caused by a resize, wrap toggle, filtering, or a batch of evictions.
func (m *Model) rememberViewport() {
	view := m.renderedLogs
	if len(view.entries) == 0 {
		return
	}
	if m.logAnchors == nil {
		m.logAnchors = make(map[string]logViewAnchor)
	}
	row := m.viewport.YOffset()
	index := min(m.viewport.lineAt(row), len(view.entries)-1)
	anchor := logViewAnchor{
		entryID: view.entries[index].retentionID,
		cell:    (row - m.viewport.lineStart(index)) * m.viewport.contentWidth,
	}
	cursor := m.cursorLines[view.stream]
	if cursor >= 0 && cursor < len(view.entries) {
		anchor.cursorID = view.entries[cursor].retentionID
	}
	m.logAnchors[view.stream] = anchor
}

func (m Model) anchoredOffset(entries []LogEntry, width, fallback int) int {
	anchor, ok := m.logAnchors[m.selected]
	if !ok || len(entries) == 0 {
		return fallback
	}
	index := nearestEntryIndex(entries, anchor.entryID)
	row := m.viewport.lineStart(index)
	if m.softWrap && entries[index].retentionID == anchor.entryID {
		row += min(anchor.cell/width, m.viewport.lineStart(index+1)-row-1)
	}
	return row
}

func (m *Model) restoreCursor(entries []LogEntry) {
	anchor, ok := m.logAnchors[m.selected]
	if ok && anchor.cursorID != 0 && len(entries) > 0 {
		m.cursorLines[m.selected] = nearestEntryIndex(entries, anchor.cursorID)
	}
	m.clampLogCursor(len(entries))
}

func (m *Model) restoreSelection(entries []LogEntry) {
	view := m.renderedLogs
	if !m.selection.active() || view.stream != m.selected || len(view.entries) == 0 {
		return
	}
	oldAnchor, oldCursor := m.selection.anchor.line, m.selection.cursor.line
	if oldAnchor < 0 || oldAnchor >= len(view.entries) || oldCursor < 0 || oldCursor >= len(view.entries) {
		m.selection.clear()
		return
	}
	anchor := entryIndex(entries, view.entries[oldAnchor].retentionID)
	cursor := entryIndex(entries, view.entries[oldCursor].retentionID)
	if anchor < 0 || cursor < 0 {
		m.selection.clear()
		m.setStatus("selection expired from log history")
		return
	}
	m.selection.anchor.line = anchor
	m.selection.cursor.line = cursor
}
