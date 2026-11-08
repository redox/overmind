package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

func TestVisualModeYankCopiesAndClears(t *testing.T) {
	stubClipboardWrite(t)
	m := selectionTestModel()
	m.logsFocused = true
	m.cursorLines["web"] = 0
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "v"}))
	m = updated.(Model)
	if m.selection.kind != selectionVisual {
		t.Fatalf("kind = %v, want visual", m.selection.kind)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "j"}))
	m = updated.(Model)
	if m.selection.cursor.line != 1 {
		t.Fatalf("cursor line = %d, want 1", m.selection.cursor.line)
	}

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y"}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("yank should return clipboard cmd")
	}
	// char-wise: v at col 0, j keeps col 0 → inclusive end is first rune of next line
	if got := fmt.Sprint(cmd()); got != "alpha\nb" {
		t.Fatalf("clipboard = %q, want %q", got, "alpha\nb")
	}
	if m.selection.active() {
		t.Fatal("yank should clear selection")
	}
	if m.status != "copying…" {
		t.Fatalf("status = %q, want copying…", m.status)
	}
	if !m.logsFocused {
		t.Fatal("yank should keep logs focused")
	}
}

func TestVisualLineModeYank(t *testing.T) {
	stubClipboardWrite(t)
	m := selectionTestModel()
	m.logsFocused = true
	m.cursorLines["web"] = 1
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "V"}))
	m = updated.(Model)
	if m.selection.kind != selectionVisualLine {
		t.Fatalf("kind = %v, want visual line", m.selection.kind)
	}
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "k"}))
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y"}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected clipboard cmd")
	}
	if got := fmt.Sprint(cmd()); got != "alpha\nbeta" {
		t.Fatalf("clipboard = %q, want %q", got, "alpha\nbeta")
	}
}

func TestEscClearsSelectionKeepsLogsFocus(t *testing.T) {
	m := selectionTestModel()
	m.logsFocused = true
	m.cursorLines["web"] = 0
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "v"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)
	if m.selection.active() {
		t.Fatal("Esc should clear selection")
	}
	if !m.logsFocused {
		t.Fatal("Esc should keep logs focused when clearing selection")
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)
	if m.logsFocused {
		t.Fatal("second Esc should blur logs")
	}
}

func TestSuperCYankWithSelection(t *testing.T) {
	stubClipboardWrite(t)
	m := selectionTestModel()
	m.logsFocused = true
	m.cursorLines["web"] = 0
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "V"}))
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModSuper}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("super+c should yank")
	}
	if got := fmt.Sprint(cmd()); got != "alpha" {
		t.Fatalf("clipboard = %q, want %q", got, "alpha")
	}
}

func TestMouseDragBuildsSelectionThenYank(t *testing.T) {
	stubClipboardWrite(t)
	m := selectionTestModel()
	m.width = 120
	m.height = 24
	m.resizeViewport()
	m.refreshViewport()

	// logs origin x = 37; workspace y starts at screen y=1
	// gutter 1 when focused after click; first line "alpha" at yOffset 0
	click := tea.Mouse{X: processListWidth + 1 + 1, Y: 1, Button: tea.MouseLeft}
	updated, _ := m.Update(tea.MouseClickMsg(click))
	m = updated.(Model)
	if !m.logsFocused {
		t.Fatal("mouse click should focus logs")
	}
	if m.selection.kind != selectionMouse || !m.selection.dragging {
		t.Fatalf("selection = %#v", m.selection)
	}

	updated, _ = m.Update(tea.MouseMotionMsg(tea.Mouse{
		X: processListWidth + 1 + 5, Y: 2, Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.selection.cursor.line != 1 {
		t.Fatalf("cursor line = %d, want 1", m.selection.cursor.line)
	}

	updated, _ = m.Update(tea.MouseReleaseMsg(tea.Mouse{
		X: processListWidth + 1 + 5, Y: 2, Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.selection.dragging {
		t.Fatal("release should end drag")
	}
	if !m.selection.active() {
		t.Fatal("selection should remain after release")
	}

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y"}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected yank cmd")
	}
	text := fmt.Sprint(cmd())
	if !strings.Contains(text, "alpha") || !strings.Contains(text, "beta") {
		t.Fatalf("clipboard = %q", text)
	}
}

func TestVisualFooterShowsYankHint(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := selectionTestModel()
	m.logsFocused = true
	m.selection = logSelection{kind: selectionVisual, anchor: logPos{}, cursor: logPos{}}

	footer := ansi.Strip(m.renderContextFooter(newTheme(m.darkBackground)))
	for _, want := range []string{"VISUAL", "y/", "copy", "Esc cancel"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("footer missing %q:\n%s", want, footer)
		}
	}

	m.selection.kind = selectionVisualLine
	footer = ansi.Strip(m.renderContextFooter(newTheme(m.darkBackground)))
	if !strings.Contains(footer, "VISUAL LINE") {
		t.Fatalf("footer missing VISUAL LINE:\n%s", footer)
	}
}

func selectionTestModel() Model {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web", State: protocol.ProcessStateRunning}}
	indexProcesses(&m)
	m.logs.Append(LogEntry{Process: "web", Text: "alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "beta"})
	m.logs.Append(LogEntry{Process: "web", Text: "gamma"})
	m.selected = "web"
	m.follow["web"] = false
	return m
}

func TestMouseSelectionFocusKeepsGeometry(t *testing.T) {
	m := selectionTestModel()
	m.refreshViewport()
	before := m.viewport.View()
	pos, ok := m.mapLogsLocal(3, 0)
	if !ok {
		t.Fatal("map failed")
	}
	m.beginMouseSelection(3, 0)
	if m.selection.anchor != pos {
		t.Fatalf("anchor = %+v, original = %+v", m.selection.anchor, pos)
	}
	// Selection highlighting may change ANSI styling, but not visible cell positions.
	if ansi.StringWidth(strings.Split(before, "\n")[0]) != ansi.StringWidth(strings.Split(m.viewport.View(), "\n")[0]) {
		t.Fatal("focus changed viewport width")
	}
}

func TestMouseDragAtVisibleEdgeDoesNotScroll(t *testing.T) {
	m := selectionTestModel()
	for i := 0; i < 60; i++ {
		m.logs.Append(LogEntry{Process: "web", Text: fmt.Sprint(i)})
	}
	m.logsFocused = true
	m.refreshViewport()
	m.viewport.SetYOffset(10)
	m.scrollOffsets[m.selected] = 10
	m.beginMouseSelection(3, 2)
	m.updateMouseSelection(3, 0)
	if got := m.viewport.YOffset(); got != 10 {
		t.Fatalf("offset = %d, want 10", got)
	}
}

func TestVisualSelectionMovesByGrapheme(t *testing.T) {
	m := selectionTestModel()
	m.logs = NewLogBuffer(defaultLogMaxEntries, defaultLogMaxBytes)
	m.logs.Append(LogEntry{Process: "web", Text: "e\u0301👩‍💻x"})
	m.logsFocused = true
	m.selection = logSelection{kind: selectionVisual}
	m.extendSelectionByCols(1)
	if m.selection.cursor.col != 2 {
		t.Fatalf("right = %d, want 2", m.selection.cursor.col)
	}
	m.extendSelectionByCols(1)
	if m.selection.cursor.col != 5 {
		t.Fatalf("right = %d, want 5", m.selection.cursor.col)
	}
	m.extendSelectionByCols(-1)
	if m.selection.cursor.col != 2 {
		t.Fatalf("left = %d, want 2", m.selection.cursor.col)
	}
}

func stubClipboardWrite(t *testing.T) {
	t.Helper()
	old := writeSystemClipboard
	t.Cleanup(func() { writeSystemClipboard = old })
	writeSystemClipboard = func(string) error { return nil }
}

func TestMouseClickKeepsFollowUntilDrag(t *testing.T) {
	for _, following := range []bool{false, true} {
		m := selectionTestModel()
		m.follow[m.selected] = following
		m.refreshViewport()
		m.beginMouseSelection(3, 0)
		m.finishMouseSelection()
		if got := m.follow[m.selected]; got != following {
			t.Fatalf("follow = %v, want %v", got, following)
		}
	}
}

func TestMouseDragPausesFollowing(t *testing.T) {
	m := selectionTestModel()
	m.follow[m.selected] = true
	m.refreshViewport()
	m.beginMouseSelection(3, 0)
	m.updateMouseSelection(4, 1)
	m.finishMouseSelection()
	if m.follow[m.selected] {
		t.Fatal("drag must pause following")
	}
}

func TestVisualSelectionLeftCrossesLine(t *testing.T) {
	m := selectionTestModel()
	m.logsFocused = true
	m.selection = logSelection{kind: selectionVisual, anchor: logPos{line: 1}, cursor: logPos{line: 1}}
	m.extendSelectionByCols(-1)
	if m.selection.cursor != (logPos{line: 0, col: 4}) {
		t.Fatalf("cursor = %+v", m.selection.cursor)
	}
}

func TestSearchHighlightKeepsSelectionGeometry(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := selectionTestModel()
	m.search.query = "alpha"
	m.refreshViewport()
	line := m.highlightSearchLine(newTheme(false), "alpha", 0)
	if ansi.Strip(line) != "alpha" {
		t.Fatalf("search inserted cells into selectable text: %q", line)
	}
}

func TestVisualSelectionRevealsEndpoint(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		m := selectionTestModel()
		m.logs = NewLogBuffer(defaultLogMaxEntries, defaultLogMaxBytes)
		m.logs.Append(LogEntry{Process: "web", Text: strings.Repeat("界", 30)})
		m.viewport.SetWidth(10)
		m.viewport.SetHeight(2)
		m.softWrap = wrap
		m.viewport.SoftWrap = wrap
		m.logsFocused = true
		m.refreshViewport()
		m.beginVisualSelection(selectionVisual)
		for i := 0; i < 12; i++ {
			m.extendSelectionByCols(1)
		}
		if wrap && m.viewport.YOffset() == 0 {
			t.Fatal("wrapped endpoint remains below viewport")
		}
		if !wrap && m.viewport.XOffset() == 0 {
			t.Fatal("endpoint remains right of viewport")
		}
	}
}

func TestOpeningOverlayClearsCachedSelection(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := selectionTestModel()
	m.selection = logSelection{kind: selectionVisualLine}
	m.refreshViewport()
	m.openOverlay(overlayHelp)
	m.closeOverlay()
	before := m.viewport.View()
	m.refreshViewport()
	if before != m.viewport.View() {
		t.Fatal("overlay left stale selection rendering in viewport")
	}
}

func TestNoColorSelectionHasGutterCue(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := selectionTestModel()
	m.selection = logSelection{kind: selectionVisualLine}
	m.refreshViewport()
	if !strings.HasPrefix(m.viewport.View(), "│ alpha") {
		t.Fatalf("missing selection range cue: %q", m.viewport.View())
	}
}

func TestMouseDragIntoBlankRowsSelectsThroughLastEntry(t *testing.T) {
	m := selectionTestModel()
	m.refreshViewport()
	m.beginMouseSelection(2, 0)
	m.updateMouseSelection(2, 10)
	if m.selection.cursor != (logPos{line: 2, col: 4}) {
		t.Fatalf("endpoint=%+v, want end of gamma", m.selection.cursor)
	}
}
