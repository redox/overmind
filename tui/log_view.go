package tui

import "github.com/charmbracelet/x/ansi"

type logLineFormat struct {
	buffer     *LogBuffer
	stream     string
	dark       bool
	noColor    bool
	timestamps bool
}

func (m *Model) resizeViewport() {
	h := m.height - 3
	w := m.width
	if m.width >= wideLayoutBreakpoint {
		w -= processListWidth + 1
	} else {
		h--
	}
	if h < 1 {
		h = 1
	}
	if w < 1 {
		w = 1
	}
	m.viewport.SetWidth(w)
	m.viewport.SetHeight(h)
}

func (m *Model) refreshViewport() {
	m.rememberViewport()
	offset := m.scrollOffsets[m.selected]
	if m.viewportStream == m.selected {
		offset = m.viewport.YOffset()
	}
	t := newTheme(m.darkBackground)
	entries := m.refreshSearchMatches()
	m.restoreSelection(entries)
	m.restoreCursor(entries)
	if m.follow[m.selected] {
		m.cursorLines[m.selected] = len(entries) - 1
	}
	width := m.logContentWidth()
	format := logLineFormat{
		buffer: m.logs, stream: m.selected, dark: m.darkBackground,
		noColor: t.noColor, timestamps: m.showTimestamps,
	}
	lines := m.formatLogLines(t, entries, format)
	m.viewport.setLines(lines, width, m.softWrap)
	if m.follow[m.selected] {
		m.viewport.GotoBottom()
	} else {
		m.viewport.SetYOffset(max(0, m.anchoredOffset(entries, width, offset)))
		m.clampLogCursor(len(entries))
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
	m.viewportStream = m.selected
	m.renderedLogs = renderedLogView{
		stream: m.selected, entries: entries, format: format,
	}
	m.acknowledgeActivity()
}

func (m *Model) formatLogLines(t theme, entries []LogEntry, format logLineFormat) []logLine {
	previous := m.renderedLogs
	oldLines := m.viewport.lines
	if previous.format != format {
		previous = renderedLogView{}
	}
	lines := make([]logLine, len(entries))
	oldIndex := 0
	// Both snapshots are ordered by retention ID, even when a filter hides
	// some entries. Reuse the overlap and format only entries new to the view.
	for i, entry := range entries {
		for oldIndex < len(previous.entries) && previous.entries[oldIndex].retentionID < entry.retentionID {
			oldIndex++
		}
		if oldIndex < len(previous.entries) && previous.entries[oldIndex].retentionID == entry.retentionID {
			lines[i] = oldLines[oldIndex]
			continue
		}
		text := m.formatLogLine(t, entry)
		lines[i] = logLine{text: text, cells: ansi.StringWidth(text)}
	}
	return lines
}

func (m *Model) formatLogLine(t theme, entry LogEntry) string {
	text := entry.Text
	if entry.Kind == LogEntryState {
		text = t.stateEventMarker(entry.State)
	}
	if m.selected == tabAll {
		process := sanitizeLine(entry.Process)
		if process == "" {
			process = "system"
		}
		if idx, ok := m.procIndex[process]; ok {
			process = t.processName(process, m.processes[idx].Color)
		}
		text = process + " | " + text
	}
	if m.showTimestamps && !entry.Timestamp.IsZero() {
		text = entry.Timestamp.Format("15:04:05.000") + " " + text
	}
	return text
}
