package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

type selectionKind int

const (
	selectionNone selectionKind = iota
	selectionVisual
	selectionVisualLine
	selectionMouse
)

type logPos struct {
	line int
	col  int
}

type logSelection struct {
	kind          selectionKind
	anchor        logPos
	cursor        logPos
	dragging      bool
	resumeOnClick bool
}

func (s logSelection) active() bool {
	return s.kind != selectionNone
}

func (s logSelection) normalized() (logPos, logPos) {
	start, end := s.anchor, s.cursor
	if start.line > end.line || (start.line == end.line && start.col > end.col) {
		return end, start
	}
	return start, end
}

func (s logSelection) lineRange() (int, int) {
	start, end := s.anchor.line, s.cursor.line
	if start > end {
		return end, start
	}
	return start, end
}

func selectedText(lines []string, sel logSelection) string {
	if !sel.active() || len(lines) == 0 {
		return ""
	}
	if sel.kind == selectionVisualLine {
		lo, hi := sel.lineRange()
		lo = max(0, min(lo, len(lines)-1))
		hi = max(0, min(hi, len(lines)-1))
		return strings.Join(lines[lo:hi+1], "\n")
	}

	start, end := sel.normalized()
	start.line = max(0, min(start.line, len(lines)-1))
	end.line = max(0, min(end.line, len(lines)-1))

	if start.line == end.line {
		runes := []rune(lines[start.line])
		start.col = graphemeStart(runes, clampCol(start.col, len(runes)))
		end.col = clampCol(end.col, len(runes))
		if start.col > end.col {
			start.col, end.col = end.col, start.col
		}
		if start.col >= len(runes) {
			return ""
		}
		endExcl := graphemeEnd(runes, end.col)
		return string(runes[start.col:endExcl])
	}

	var b strings.Builder
	first := []rune(lines[start.line])
	start.col = graphemeStart(first, clampCol(start.col, len(first)))
	if start.col < len(first) {
		b.WriteString(string(first[start.col:]))
	}
	b.WriteByte('\n')
	for i := start.line + 1; i < end.line; i++ {
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	last := []rune(lines[end.line])
	end.col = clampCol(end.col, len(last))
	if len(last) > 0 {
		b.WriteString(string(last[:graphemeEnd(last, end.col)]))
	}
	return b.String()
}

func clampCol(col, length int) int {
	if length <= 0 {
		return 0
	}
	if col < 0 {
		return 0
	}
	if col >= length {
		return length - 1
	}
	return col
}

func highlightSelectionSpan(line string, startCol, endCol int, style func(string) string) string {
	runes := []rune(ansi.Strip(line))
	if len(runes) == 0 {
		return line
	}
	startCol = max(0, min(startCol, len(runes)-1))
	endCol = max(0, min(endCol, len(runes)-1))
	if startCol > endCol {
		startCol, endCol = endCol, startCol
	}
	startCol = graphemeStart(runes, startCol)
	endCol = graphemeEnd(runes, endCol) - 1
	before := string(runes[:startCol])
	mid := string(runes[startCol : endCol+1])
	after := string(runes[endCol+1:])
	return before + style(mid) + after
}

// screenToLogsLocal maps a terminal cell to coordinates inside the logs viewport.
// Returns false when the click is outside the logs pane.
func screenToLogsLocal(width, height, screenX, screenY int) (localX, localY int, ok bool) {
	if width < minWidth || height < minHeight || screenX < 0 || screenX >= width {
		return 0, 0, false
	}
	if screenY < 1 || screenY >= height-2 {
		// outside workspace (top bar / status / footer)
		return 0, 0, false
	}
	workspaceY := screenY - 1
	workspaceHeight := max(1, height-3)

	if width >= wideLayoutBreakpoint {
		logsOriginX := processListWidth + 1
		if screenX < logsOriginX {
			return 0, 0, false
		}
		return screenX - logsOriginX, workspaceY, true
	}

	if workspaceHeight <= 1 || workspaceY < 1 {
		return 0, 0, false
	}
	return screenX, workspaceY - 1, true
}

// Columns are rune offsets at grapheme boundaries; terminal cells are not runes.
func displayColToRuneIndex(runes []rune, displayCol int) int {
	g := uniseg.NewGraphemes(string(runes))
	cell, offset, last := 0, 0, 0
	for g.Next() {
		cluster := g.Str()
		width := ansi.StringWidth(cluster)
		if cell+width > displayCol {
			return offset
		}
		last = offset
		cell += width
		offset += len([]rune(cluster))
	}
	return last
}

func graphemeStart(runes []rune, col int) int {
	offset := 0
	g := uniseg.NewGraphemes(string(runes))
	for g.Next() {
		next := offset + len([]rune(g.Str()))
		if col < next {
			return offset
		}
		offset = next
	}
	return offset
}

func graphemeEnd(runes []rune, col int) int {
	offset := 0
	g := uniseg.NewGraphemes(string(runes))
	for g.Next() {
		offset += len([]rune(g.Str()))
		if col < offset {
			return offset
		}
	}
	return offset
}

func (s *logSelection) clear() {
	*s = logSelection{}
}

func (s logSelection) label() string {
	switch s.kind {
	case selectionVisualLine:
		return "VISUAL LINE"
	case selectionVisual, selectionMouse:
		return "VISUAL"
	default:
		return ""
	}
}

func (m *Model) clearSelection() {
	if !m.selection.active() {
		return
	}
	m.selection.clear()
	m.refreshViewport()
}

func (m *Model) beginVisualSelection(kind selectionKind) {
	m.ensureLogCursor()
	line := m.cursorLines[m.selected]
	if line < 0 {
		return
	}
	pos := logPos{line: line, col: 0}
	m.selection = logSelection{
		kind:   kind,
		anchor: pos,
		cursor: pos,
	}
	m.follow[m.selected] = false
	m.refreshViewport()
}

func (m *Model) beginMouseSelection(localX, localY int) {
	// Map against the frame the user actually clicked before changing focus.
	pos, ok := m.mapLogsLocal(localX, localY)
	if !ok {
		m.focusLogs()
		return
	}
	if len(m.renderedLogs.entries) > 0 && m.renderedLogs.stream == m.selected && entryIndex(m.visibleEntries(), m.renderedLogs.entries[pos.line].retentionID) < 0 {
		m.logsFocused = true
		m.refreshViewport()
		m.setStatus("clicked text expired from log history")
		return
	}
	m.logsFocused = true
	m.ensureLogCursor()
	m.selection = logSelection{
		kind:          selectionMouse,
		anchor:        pos,
		cursor:        pos,
		dragging:      true,
		resumeOnClick: m.follow[m.selected],
	}
	m.cursorLines[m.selected] = pos.line
	m.follow[m.selected] = false
	m.refreshViewport()
}

// finishMouseSelection returns whether a drag selected a range of text.
func (m *Model) finishMouseSelection() bool {
	dragged := m.selection.anchor != m.selection.cursor
	m.selection.dragging = false
	if !dragged {
		resume := m.selection.resumeOnClick
		m.selection.clear()
		m.follow[m.selected] = resume
	}
	m.refreshViewport()
	return dragged
}

func (m *Model) updateMouseSelection(localX, localY int) {
	m.maybeAutoscrollSelection(localY)
	localY = max(0, min(localY, m.viewport.Height()-1))
	localX = max(0, min(localX, m.viewport.Width()-1))
	pos, ok := m.mapLogsLocal(localX, localY)
	if !ok {
		entries := m.visibleEntries()
		if m.renderedLogs.stream == m.selected && len(m.renderedLogs.entries) > 0 {
			entries = m.renderedLogs.entries
		}
		if len(entries) == 0 {
			return
		}
		last := len(entries) - 1
		runes := []rune(ansi.Strip(m.plainEntryLine(entries[last])))
		pos = logPos{line: last, col: graphemeStart(runes, max(0, len(runes)-1))}
	}

	m.selection.cursor = pos
	m.cursorLines[m.selected] = pos.line
	m.follow[m.selected] = false
	m.refreshViewport()
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) maybeAutoscrollSelection(localY int) {
	height := m.viewport.Height()
	if height <= 0 {
		return
	}
	switch {
	case localY < 0:
		m.viewport.ScrollUp(1)
	case localY >= height:
		m.viewport.ScrollDown(1)
	}
}

func (m Model) mapLogsLocal(localX, localY int) (logPos, bool) {
	v := m.viewport
	if localY < 0 || m.renderedLogs.stream != m.selected {
		return logPos{}, false
	}
	row := v.yOffset + localY
	line := v.lineAt(row)
	if line >= len(v.lines) {
		return logPos{}, false
	}
	gutter := v.width - v.contentWidth
	cell := max(0, localX-gutter+v.xOffset) + (row-v.lineStart(line))*v.contentWidth
	runes := []rune(ansi.Strip(v.lines[line].text))
	return logPos{line: line, col: displayColToRuneIndex(runes, cell)}, true
}

func (m *Model) extendSelectionByLines(delta int) {
	entries := m.visibleEntries()
	if len(entries) == 0 || !m.selection.active() {
		return
	}
	line := m.selection.cursor.line + delta
	line = max(0, min(line, len(entries)-1))
	m.selection.cursor.line = line
	if m.selection.kind == selectionVisualLine {
		m.selection.cursor.col = 0
	} else {
		runes := []rune(ansi.Strip(m.plainEntryLine(entries[line])))
		m.selection.cursor.col = graphemeStart(runes, clampCol(m.selection.cursor.col, len(runes)))
	}
	m.cursorLines[m.selected] = line
	m.follow[m.selected] = false
	m.refreshViewport()
	m.ensureSelectionCursorVisible()
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) extendSelectionByCols(delta int) {
	entries := m.visibleEntries()
	if len(entries) == 0 || !m.selection.active() || m.selection.kind == selectionVisualLine {
		return
	}
	line := m.selection.cursor.line
	line = max(0, min(line, len(entries)-1))
	runes := []rune(ansi.Strip(m.plainEntryLine(entries[line])))
	col := m.selection.cursor.col
	switch {
	case delta > 0:
		col = graphemeEnd(runes, col)
	case delta < 0 && col == 0:
		col = -1
	case delta < 0:
		col = graphemeStart(runes, col-1)
	}
	switch {
	case col < 0 && line > 0:
		line--
		runes = []rune(ansi.Strip(m.plainEntryLine(entries[line])))
		col = graphemeStart(runes, max(0, len(runes)-1))
	case col >= len(runes) && line < len(entries)-1:
		line++
		col = 0
	default:
		col = clampCol(col, len(runes))
	}
	m.selection.cursor = logPos{line: line, col: col}
	m.cursorLines[m.selected] = line
	m.follow[m.selected] = false
	m.refreshViewport()
	m.ensureSelectionCursorVisible()
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) extendSelectionToLine(index int) {
	entries := m.visibleEntries()
	if len(entries) == 0 || !m.selection.active() {
		return
	}
	if index < 0 {
		index = len(entries) - 1
	}
	index = max(0, min(index, len(entries)-1))
	m.selection.cursor.line = index
	if m.selection.kind != selectionVisualLine {
		runes := []rune(ansi.Strip(m.plainEntryLine(entries[index])))
		if index == 0 {
			m.selection.cursor.col = 0
		} else {
			m.selection.cursor.col = clampCol(len(runes)-1, len(runes))
		}
	}
	m.cursorLines[m.selected] = index
	m.follow[m.selected] = false
	m.refreshViewport()
	m.ensureSelectionCursorVisible()
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) ensureSelectionCursorVisible() {
	entries := m.visibleEntries()
	pos := m.selection.cursor
	if pos.line < 0 || pos.line >= len(entries) {
		return
	}
	runes := []rune(ansi.Strip(m.plainEntryLine(entries[pos.line])))
	col := graphemeStart(runes, clampCol(pos.col, len(runes)))
	end := graphemeEnd(runes, col)
	startCell := ansi.StringWidth(string(runes[:col]))
	endCell := ansi.StringWidth(string(runes[:end]))
	m.ensureLogVisible(pos.line, startCell, endCell)
}

func (m Model) yankSelection() (tea.Model, tea.Cmd) {
	if !m.selection.active() {
		return m, nil
	}
	cmd := m.copySelectionCmd()
	m.selection.clear()
	m.setStatus("copying…")
	m.refreshViewport()
	return m, cmd
}
