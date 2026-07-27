package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	kind     selectionKind
	anchor   logPos
	cursor   logPos
	dragging bool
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
		start.col = clampCol(start.col, len(runes))
		end.col = clampCol(end.col, len(runes))
		if start.col > end.col {
			start.col, end.col = end.col, start.col
		}
		if start.col >= len(runes) {
			return ""
		}
		endExcl := min(end.col+1, len(runes))
		return string(runes[start.col:endExcl])
	}

	var b strings.Builder
	first := []rune(lines[start.line])
	start.col = clampCol(start.col, len(first))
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
		b.WriteString(string(last[:min(end.col+1, len(last))]))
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
	before := string(runes[:startCol])
	mid := string(runes[startCol : endCol+1])
	after := string(runes[endCol+1:])
	return before + style(mid) + after
}

// screenToLogsLocal maps a terminal cell to coordinates inside the logs viewport.
// Returns false when the click is outside the logs pane.
func screenToLogsLocal(width, height, screenX, screenY int) (localX, localY int, ok bool) {
	if width < minWidth || height < minHeight {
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

type viewportMapInput struct {
	localX       int
	localY       int
	yOffset      int
	xOffset      int
	gutter       int
	viewWidth    int
	softWrap     bool
	contentWidth int
}

func viewportToLogPos(lines []string, in viewportMapInput) (logPos, bool) {
	if len(lines) == 0 || in.localY < 0 || in.contentWidth < 1 {
		return logPos{}, false
	}
	contentX := in.localX - in.gutter + in.xOffset
	if contentX < 0 {
		contentX = 0
	}

	if !in.softWrap {
		line := in.yOffset + in.localY
		if line < 0 || line >= len(lines) {
			return logPos{}, false
		}
		runes := []rune(ansi.Strip(lines[line]))
		col := displayColToRuneIndex(runes, contentX)
		return logPos{line: line, col: col}, true
	}

	visual := in.yOffset + in.localY
	if visual < 0 {
		return logPos{}, false
	}
	remaining := visual
	for i, line := range lines {
		plain := ansi.Strip(line)
		width := max(1, ansi.StringWidth(plain))
		height := (width + in.contentWidth - 1) / in.contentWidth
		if height < 1 {
			height = 1
		}
		if remaining < height {
			colDisplay := remaining*in.contentWidth + contentX
			runes := []rune(plain)
			col := displayColToRuneIndex(runes, colDisplay)
			return logPos{line: i, col: col}, true
		}
		remaining -= height
	}
	return logPos{}, false
}

func displayColToRuneIndex(runes []rune, displayCol int) int {
	if len(runes) == 0 {
		return 0
	}
	if displayCol <= 0 {
		return 0
	}
	width := 0
	for i, r := range runes {
		w := ansi.StringWidth(string(r))
		if w < 1 {
			w = 1
		}
		if width+w > displayCol {
			return i
		}
		width += w
		if width == displayCol {
			if i+1 < len(runes) {
				return i + 1
			}
			return i
		}
	}
	return len(runes) - 1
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
	wasFocused := m.logsFocused
	m.logsFocused = true
	m.ensureLogCursor()
	if !wasFocused {
		m.syncViewportCursorGutter(newTheme(m.darkBackground))
	}
	pos, ok := m.mapLogsLocal(localX, localY)
	if !ok {
		m.focusLogs()
		return
	}
	m.selection = logSelection{
		kind:     selectionMouse,
		anchor:   pos,
		cursor:   pos,
		dragging: true,
	}
	m.cursorLines[m.selected] = pos.line
	m.follow[m.selected] = false
	m.refreshViewport()
}

func (m *Model) updateMouseSelection(localX, localY int) {
	pos, ok := m.mapLogsLocal(localX, localY)
	if !ok {
		return
	}
	m.selection.cursor = pos
	m.cursorLines[m.selected] = pos.line
	m.follow[m.selected] = false
	m.maybeAutoscrollSelection(localY)
	m.refreshViewport()
	m.viewport.EnsureVisible(pos.line, 0, m.viewport.Width())
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) maybeAutoscrollSelection(localY int) {
	height := m.viewport.Height()
	if height <= 0 {
		return
	}
	switch {
	case localY <= 0:
		m.viewport.ScrollUp(1)
	case localY >= height-1:
		m.viewport.ScrollDown(1)
	}
}

func (m Model) mapLogsLocal(localX, localY int) (logPos, bool) {
	entries := m.visibleEntries()
	lines := make([]string, len(entries))
	for i, entry := range entries {
		lines[i] = ansi.Strip(m.plainEntryLine(entry))
	}
	gutter := 0
	if m.logsFocused {
		if newTheme(m.darkBackground).noColor {
			gutter = 2
		} else {
			gutter = 1
		}
	}
	contentWidth := max(1, m.viewport.Width()-gutter)
	return viewportToLogPos(lines, viewportMapInput{
		localX:       localX,
		localY:       localY,
		yOffset:      m.viewport.YOffset(),
		xOffset:      m.viewport.XOffset(),
		gutter:       gutter,
		viewWidth:    m.viewport.Width(),
		softWrap:     m.softWrap,
		contentWidth: contentWidth,
	})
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
		m.selection.cursor.col = clampCol(m.selection.cursor.col, len(runes))
	}
	m.cursorLines[m.selected] = line
	m.follow[m.selected] = false
	m.refreshViewport()
	m.viewport.EnsureVisible(line, 0, m.viewport.Width())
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
	col := m.selection.cursor.col + delta
	switch {
	case col < 0 && line > 0:
		line--
		runes = []rune(ansi.Strip(m.plainEntryLine(entries[line])))
		col = max(0, len(runes)-1)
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
	m.viewport.EnsureVisible(line, 0, m.viewport.Width())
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
	m.viewport.EnsureVisible(index, 0, m.viewport.Width())
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m Model) yankSelection() (tea.Model, tea.Cmd) {
	if !m.selection.active() {
		return m, nil
	}
	entries := m.visibleEntries()
	lines := make([]string, len(entries))
	for i, entry := range entries {
		lines[i] = ansi.Strip(m.plainEntryLine(entry))
	}
	text := selectedText(lines, m.selection)
	m.selection.clear()
	m.setStatus("copied")
	m.refreshViewport()
	return m, tea.SetClipboard(text)
}
