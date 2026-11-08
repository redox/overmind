package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/redox/overmind/v2/protocol"
)

func retentionModel() Model {
	m := selectionTestModel()
	m.logs = NewLogBuffer(6, 0)
	m.viewport.SetWidth(12)
	m.viewport.SetHeight(1)
	m.softWrap = true
	m.viewport.SoftWrap = true
	m.follow["web"] = false
	for _, text := range []string{strings.Repeat("a", 30), strings.Repeat("b", 30), "target", "keep fourth", "keep fifth", "keep last"} {
		m.logs.Append(LogEntry{Process: "web", Text: text})
	}
	m.refreshViewport()
	m.moveLogCursorTo(2)
	return m
}

func TestHiddenStreamRetainsAnchorAcrossLayoutAndEviction(t *testing.T) {
	m := retentionModel()
	m.selectTab("worker")
	m.refreshViewport()
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "worker", Log: &protocol.LogPayload{Line: "incoming retention event"}}, false)
	m.viewport.SetWidth(22)
	m.refreshViewport()
	m.selectTab("web")
	m.refreshViewport()
	if !strings.Contains(m.viewport.View(), "target") {
		t.Fatalf("lost anchor after resize: %q", m.viewport.View())
	}
}

func TestHiddenStreamRetainsAnchorAcrossFilterChanges(t *testing.T) {
	m := retentionModel()
	m.moveLogCursorTo(3)
	m.selectTab("worker")
	m.refreshViewport()
	m.search = searchState{query: "keep", filter: true}
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "worker", Log: &protocol.LogPayload{Line: "incoming retention event"}}, false)
	m.selectTab("web")
	m.refreshViewport()
	if !strings.Contains(m.viewport.View(), "keep four") {
		t.Fatalf("lost filtered anchor: %q", m.viewport.View())
	}
}

func TestMouseClickUsesDisplayedBatch(t *testing.T) {
	m := selectionTestModel()
	m.viewport.SetHeight(2)
	m.follow["web"] = true
	m.refreshViewport()
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "incoming retention event"}}, false)
	m.flushPending = true
	updated, _ := m.Update(tea.MouseClickMsg(tea.Mouse{X: processListWidth + 3, Y: 1, Button: tea.MouseLeft}))
	m = updated.(Model)
	entries := m.visibleEntries()
	if got := entries[m.selection.anchor.line].Text; got != "beta" {
		t.Fatalf("clicked %q, want displayed beta", got)
	}
}

func TestMouseClickDoesNotSelectReplacementAfterEviction(t *testing.T) {
	m := selectionTestModel()
	m.logs = NewLogBuffer(2, 0)
	m.logs.Append(LogEntry{Process: "web", Text: "old"})
	m.logs.Append(LogEntry{Process: "web", Text: "second"})
	m.follow["web"] = false
	m.viewport.SetHeight(2)
	m.refreshViewport()
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "replacement"}}, false)
	m.flushPending = true
	updated, _ := m.Update(tea.MouseClickMsg(tea.Mouse{X: processListWidth + 3, Y: 1, Button: tea.MouseLeft}))
	m = updated.(Model)
	if m.selection.active() {
		t.Fatalf("selected replacement for expired displayed entry: %+v", m.selection)
	}
}

func TestDuplicateSyntheticEntriesRetainDistinctAnchors(t *testing.T) {
	m := retentionModel()
	m.logs = NewLogBuffer(4, 0)
	for i := 0; i < 4; i++ {
		m.logs.Append(LogEntry{Process: "web", Text: "duplicate"})
	}
	m.refreshViewport()
	m.moveLogCursorTo(2)
	m.ingestEvent(protocol.Event{Seq: 1, Type: protocol.EventTypeLog, Process: "web", Log: &protocol.LogPayload{Line: "incoming retention event"}}, false)
	m.refreshViewport()
	if got := m.viewport.YOffset(); got != 1 {
		t.Fatalf("offset=%d, want 1", got)
	}
}

func TestFollowingHighlightsNewTailInSameRefresh(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := selectionTestModel()
	m.logsFocused = true
	m.follow["web"] = true
	m.refreshViewport()
	m.logs.Append(LogEntry{Process: "web", Text: "new tail"})
	m.refreshViewport()
	if !strings.Contains(m.viewport.View(), "> new tail") {
		t.Fatalf("tail is not highlighted: %q", m.viewport.View())
	}
}

func TestHiddenStreamPreservesCellWithinWrappedEntry(t *testing.T) {
	m := retentionModel()
	m.viewport.SetYOffset(2)
	m.selectTab("worker")
	m.refreshViewport()
	m.viewport.SetWidth(22)
	m.refreshViewport()
	m.selectTab("web")
	m.refreshViewport()
	if got := m.viewport.YOffset(); got != 1 {
		t.Fatalf("offset=%d, want same cell at row 1 after resize", got)
	}
}
