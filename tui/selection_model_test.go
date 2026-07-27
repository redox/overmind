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
	if m.status != "copied" {
		t.Fatalf("status = %q, want copied", m.status)
	}
	if !m.logsFocused {
		t.Fatal("yank should keep logs focused")
	}
}

func TestVisualLineModeYank(t *testing.T) {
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
