package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/redox/overmind/v2/protocol"
	"strings"
	"testing"
)

func navigationModel() Model {
	m := stageTwoModel(100, 12)
	for i := 0; i < 40; i++ {
		m.logs.Append(LogEntry{Process: "web", Text: fmt.Sprintf("line %02d", i)})
	}
	m.refreshViewport()
	return m
}

func TestFocusedWheelScrollsViewportImmediately(t *testing.T) {
	m := navigationModel()
	m.logsFocused = true
	m.refreshViewport()
	before := m.viewport.YOffset()
	updated, _ := m.Update(tea.MouseWheelMsg(tea.Mouse{Button: tea.MouseWheelUp}))
	m = updated.(Model)
	if got := m.viewport.YOffset(); got != before-3 {
		t.Fatalf("offset=%d want %d", got, before-3)
	}
	paused := m.viewport.YOffset()
	m.refreshViewport()
	if m.viewport.YOffset() != paused {
		t.Fatal("refresh moved paused viewport")
	}
	for i := 0; i < 20; i++ {
		updated, _ = m.Update(tea.MouseWheelMsg(tea.Mouse{Button: tea.MouseWheelDown}))
		m = updated.(Model)
	}
	if !m.follow[m.selected] || !m.viewport.AtBottom() {
		t.Fatal("wheel to bottom must resume follow regardless of cursor")
	}
}

func TestFollowClearsSelection(t *testing.T) {
	m := navigationModel()
	m.selection = logSelection{kind: selectionVisual, anchor: logPos{}, cursor: logPos{line: 2}}
	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "f"}))
	m = updated.(Model)
	if m.selection.active() || !m.follow[m.selected] || !m.viewport.AtBottom() {
		t.Fatal("follow must end selection and return to tail")
	}
}

func TestReadingAllDoesNotCreateUnread(t *testing.T) {
	m := testModel()
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "hello"}}, false)
	if m.totalUnread() != 0 {
		t.Fatal("visible followed logs must not become unread")
	}
}

func TestUnreadIsActivityAndClearsWhenFollowingAll(t *testing.T) {
	m := testModel()
	m.selected = "worker"
	m.follow["worker"] = true
	for i := 1; i <= 100; i++ {
		m.ingestEvent(protocol.Event{Seq: uint64(i), Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "hello"}}, false)
	}
	if m.unread["web"] != 1 {
		t.Fatalf("activity should be bounded, got %d", m.unread["web"])
	}
	m.selectTab(tabAll)
	m.refreshViewport()
	if m.totalUnread() != 0 {
		t.Fatal("following All must acknowledge all activity")
	}
}

func TestPausedSelectedStreamRecordsActivity(t *testing.T) {
	m := testModel()
	m.selected = "web"
	m.follow["web"] = false
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "hello"}}, false)
	if m.unread["web"] != 1 {
		t.Fatal("paused stream should show new activity")
	}
}

func TestSelectionTracksEvictedEntries(t *testing.T) {
	m := testModel()
	m.selected = "web"
	m.follow["web"] = false
	m.logs = NewLogBuffer(3, 0)
	for i := 1; i <= 3; i++ {
		m.ingestEvent(protocol.Event{Seq: uint64(i), Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: fmt.Sprint(i)}}, true)
	}
	m.refreshViewport()
	m.selection = logSelection{kind: selectionVisualLine, anchor: logPos{line: 1}, cursor: logPos{line: 2}}
	m.ingestEvent(protocol.Event{Seq: 4, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "4"}}, false)
	m.refreshViewport()
	if m.selection.anchor.line != 0 || m.selection.cursor.line != 1 {
		t.Fatalf("selection did not track retained text: %+v", m.selection)
	}
}

func TestHomeFromUnfocusedTailPauses(t *testing.T) {
	m := navigationModel()
	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyHome}))
	m = updated.(Model)
	if m.follow[m.selected] || !m.viewport.AtTop() {
		t.Fatal("Home must pause at beginning independent of focus")
	}
}

func TestWrappedKeyboardCursorRevealsLogicalLine(t *testing.T) {
	m := testModel()
	m.selected = "web"
	m.follow["web"] = false
	m.logsFocused = true
	m.viewport.SetWidth(10)
	m.viewport.SetHeight(3)
	m.softWrap = true
	m.viewport.SoftWrap = true
	m.logs.Append(LogEntry{Process: "web", Text: "0123456789012345678901234567890123456789"})
	m.logs.Append(LogEntry{Process: "web", Text: "target"})
	m.logs.Append(LogEntry{Process: "web", Text: "last"})
	m.refreshViewport()
	m.moveLogCursorTo(1)
	if !strings.Contains(ansi.Strip(m.viewport.View()), "target") {
		t.Fatalf("cursor line not visible: %q", m.viewport.View())
	}
}

func TestWrappedFilteredEvictionKeepsTopEntry(t *testing.T) {
	m := testModel()
	m.selected = "web"
	m.follow["web"] = false
	m.logs = NewLogBuffer(4, 0)
	m.softWrap = true
	m.viewport.SoftWrap = true
	m.viewport.SetWidth(12)
	m.viewport.SetHeight(1)
	m.search = searchState{query: "keep", filter: true}
	for i, text := range []string{"keep very long line which wraps", "hidden", "keep here", "keep last"} {
		m.ingestEvent(protocol.Event{Seq: uint64(i + 1), Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: text}}, true)
	}
	m.refreshViewport()
	m.moveLogCursorTo(1)
	if !strings.Contains(m.viewport.View(), "keep here") {
		t.Fatalf("initial view %q", m.viewport.View())
	}
	m.ingestEvent(protocol.Event{Seq: 5, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "new hidden"}}, false)
	m.refreshViewport()
	if !strings.Contains(m.viewport.View(), "keep here") {
		t.Fatalf("eviction moved anchor: %q", m.viewport.View())
	}
	m.ingestEvent(protocol.Event{Seq: 6, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "new hidden"}}, false)
	m.refreshViewport()
	if !strings.Contains(m.viewport.View(), "keep here") {
		t.Fatalf("hidden eviction moved anchor: %q", m.viewport.View())
	}
}

func TestCursorAtWrappedTailKeepsFollowPinned(t *testing.T) {
	m := testModel()
	m.selected = "web"
	m.follow["web"] = false
	m.logsFocused = true
	m.viewport.SetWidth(10)
	m.viewport.SetHeight(2)
	m.softWrap = true
	m.viewport.SoftWrap = true
	m.logs.Append(LogEntry{Process: "web", Text: "first"})
	m.logs.Append(LogEntry{Process: "web", Text: strings.Repeat("tail", 20)})
	m.refreshViewport()
	m.moveLogCursorTo(0)
	m.moveLogCursor(1)
	if !m.follow["web"] || !m.viewport.AtBottom() {
		t.Fatalf("following=%v offset=%d is not tail", m.follow["web"], m.viewport.YOffset())
	}
}
