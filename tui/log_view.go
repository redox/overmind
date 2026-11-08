package tui

import (
	"fmt"
	"strings"
)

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
	m.refreshSearchMatches()
	t := newTheme(m.darkBackground)
	entries := m.visibleEntries()
	m.restoreSelection(entries)
	m.restoreCursor(entries)
	if m.follow[m.selected] {
		m.cursorLines[m.selected] = len(entries) - 1
	}
	lines := make([]string, 0, len(entries))
	for lineIndex, entry := range entries {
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
			lines = append(lines, fmt.Sprintf("%s | %s", process, text))
		} else {
			lines = append(lines, text)
		}
		if m.showTimestamps && !entry.Timestamp.IsZero() {
			lines[len(lines)-1] = entry.Timestamp.Format("15:04:05.000") + " " + lines[len(lines)-1]
		}
		lines[len(lines)-1] = m.highlightSelectionLine(t, lines[len(lines)-1], lineIndex)
		lines[len(lines)-1] = m.highlightCurrentLine(t, lines[len(lines)-1], lineIndex)
		lines[len(lines)-1] = m.highlightSearchLine(t, lines[len(lines)-1], lineIndex)
		// Bubbles clamps horizontal scrolling against the full viewport width,
		// ignoring its gutter. Reserve that much trailing space so the final
		// characters remain reachable. Wrapped content needs no padding.
		if !m.softWrap {
			lines[len(lines)-1] += strings.Repeat(" ", m.viewport.Width()-m.logContentWidth())
		}
	}
	m.viewport.SetContentLines(lines)
	m.syncViewportCursorGutter(t)
	if m.follow[m.selected] {
		m.viewport.GotoBottom()
	} else {
		m.viewport.SetYOffset(max(0, m.anchoredOffset(entries, lines, offset)))
		m.clampLogCursor(len(entries))
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
	m.viewportStream = m.selected
	m.renderedLogs = renderedLogView{stream: m.selected, entries: entries, lines: lines, width: m.logContentWidth(), wrap: m.softWrap}
	m.acknowledgeActivity()
}
