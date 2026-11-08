package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

type fakeBackend struct {
	controlResult  protocol.ControlResult
	controlAction  string
	controlName    string
	connectionName string
}

func (f *fakeBackend) Watch(context.Context, uint64) (<-chan protocol.WatchFrame, error) {
	ch := make(chan protocol.WatchFrame)
	close(ch)
	return ch, nil
}

func (f *fakeBackend) Control(_ context.Context, action, process string) (protocol.ControlResult, error) {
	f.controlAction = action
	f.controlName = process
	return f.controlResult, nil
}

func (f *fakeBackend) GetConnection(_ context.Context, process string) (ConnectionInfo, error) {
	f.connectionName = process
	return ConnectionInfo{}, nil
}

func testModel() Model {
	m := NewModel(&Client{}, false)
	m.width = 80
	m.height = 24
	m.connecting = false
	m.connected = true
	m.resizeViewport()
	return m
}

func TestNewModelUsesEightMiBLogCap(t *testing.T) {
	m := NewModel(&Client{}, false)
	if m.logs.maxBytes != 8<<20 {
		t.Fatalf("max bytes = %d, want %d", m.logs.maxBytes, 8<<20)
	}
}

func TestTabCycleAndOverflow(t *testing.T) {
	m := testModel()
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", State: protocol.ProcessStateRunning},
		{Name: "worker", State: protocol.ProcessStateRunning},
		{Name: "css", State: protocol.ProcessStateRunning},
	}
	for i, p := range m.processes {
		m.procIndex[p.Name] = i
		m.follow[p.Name] = true
	}

	m.cycleTab(1)
	if m.selected != "web" {
		t.Fatalf("selected=%q", m.selected)
	}
	m.cycleTab(1)
	if m.selected != "worker" {
		t.Fatalf("selected=%q", m.selected)
	}
	m.cycleTab(-1)
	if m.selected != "web" {
		t.Fatalf("selected=%q", m.selected)
	}
}

func TestFollowPausesOnScroll(t *testing.T) {
	m := testModel()
	for _, text := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		m.logs.Append(LogEntry{Text: text})
	}
	m.follow[tabAll] = true
	m.logsFocused = true
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}))
	m = updated.(Model)
	if m.follow[tabAll] {
		t.Fatal("expected follow paused after scroll up")
	}
}

func TestWideSidebarKeysSelectProcesses(t *testing.T) {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", State: protocol.ProcessStateRunning},
		{Name: "worker", State: protocol.ProcessStateRunning},
	}
	indexProcesses(&m)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "j"}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("j selected %q, want web", m.selected)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	m = updated.(Model)
	if m.selected != "worker" {
		t.Fatalf("down selected %q, want worker", m.selected)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "k"}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("k selected %q, want web", m.selected)
	}
}

func TestCompactTabsKeepStreamCyclingParity(t *testing.T) {
	m := stageTwoModel(80, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("tab selected %q, want web", m.selected)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}))
	m = updated.(Model)
	if m.selected != tabAll {
		t.Fatalf("shift-tab selected %q, want All", m.selected)
	}
}

func TestMouseWheelScrollsLogsAndPausesFollow(t *testing.T) {
	m := stageTwoModel(80, 12)
	for i := range 30 {
		m.logs.Append(LogEntry{Process: "web", Text: fmt.Sprintf("line %02d", i)})
	}
	m.refreshViewport()
	before := m.viewport.YOffset()

	updated, _ := m.Update(tea.MouseWheelMsg(tea.Mouse{
		X:      10,
		Y:      5,
		Button: tea.MouseWheelUp,
	}))
	m = updated.(Model)

	if m.follow[tabAll] {
		t.Fatal("mouse wheel should pause follow")
	}
	if got := m.viewport.YOffset(); got >= before {
		t.Fatalf("wheel offset = %d, want less than %d", got, before)
	}
}

func TestMouseWheelScrollToBottomResumesFollowAndClearsUnread(t *testing.T) {
	m := stageTwoModel(80, 12)
	for i := range 30 {
		m.logs.Append(LogEntry{Process: "web", Text: fmt.Sprintf("line %02d", i)})
	}
	m.refreshViewport()
	m.follow[tabAll] = false
	m.unread[tabAll] = 4
	m.viewport.GotoTop()
	m.scrollOffsets[tabAll] = m.viewport.YOffset()

	for !m.viewport.AtBottom() {
		updated, _ := m.Update(tea.MouseWheelMsg(tea.Mouse{
			X:      10,
			Y:      5,
			Button: tea.MouseWheelDown,
		}))
		m = updated.(Model)
		if m.viewport.AtBottom() {
			break
		}
	}

	if !m.viewport.AtBottom() {
		t.Fatal("expected to reach bottom via mouse wheel")
	}
	if !m.follow[tabAll] {
		t.Fatal("scroll to bottom should resume follow")
	}
	if m.unread[tabAll] != 0 {
		t.Fatalf("unread=%d, want 0", m.unread[tabAll])
	}
}

func TestFocusedCursorToBottomResumesFollowAndClearsUnread(t *testing.T) {
	m := stageTwoModel(80, 12)
	for i := range 20 {
		m.logs.Append(LogEntry{Text: fmt.Sprintf("line %02d", i)})
	}
	m.logsFocused = true
	m.follow[tabAll] = false
	m.unread[tabAll] = 3
	m.cursorLines[tabAll] = 0
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnd}))
	m = updated.(Model)

	if !m.follow[tabAll] {
		t.Fatal("cursor on last line should resume follow")
	}
	if m.unread[tabAll] != 0 {
		t.Fatalf("unread=%d, want 0", m.unread[tabAll])
	}
}

func TestMouseClickSelectsOnlyVisibleWideProcessRows(t *testing.T) {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)

	updated, _ := m.Update(tea.MouseClickMsg(tea.Mouse{
		X:      2,
		Y:      3,
		Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("process click selected %q, want web", m.selected)
	}

	for _, click := range []tea.Mouse{
		{X: 2, Y: 1, Button: tea.MouseLeft},                // sidebar title
		{X: processListWidth, Y: 4, Button: tea.MouseLeft}, // separator
		{X: processListWidth + 2, Y: 4, Button: tea.MouseLeft},
	} {
		updated, _ = m.Update(tea.MouseClickMsg(click))
		m = updated.(Model)
		if m.selected != "web" {
			t.Fatalf("non-process click selected %q", m.selected)
		}
	}

	m = stageTwoModel(120, 12)
	for _, name := range []string{"one", "two", "three", "four", "five", "six", "hidden", "also-hidden"} {
		m.processes = append(m.processes, protocol.ProcessSnapshot{Name: name})
	}
	indexProcesses(&m)
	updated, _ = m.Update(tea.MouseClickMsg(tea.Mouse{
		X:      2,
		Y:      9,
		Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.selected != tabAll {
		t.Fatalf("overflow row selected hidden process %q", m.selected)
	}
}

func TestMouseClickSelectsCompactTab(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(80, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)

	updated, _ := m.Update(tea.MouseClickMsg(tea.Mouse{
		X:      len("[All] "),
		Y:      1,
		Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("compact tab click selected %q, want web", m.selected)
	}
}

func TestFollowKeyRestoresTailAfterMouseScroll(t *testing.T) {
	m := stageTwoModel(80, 12)
	for i := range 30 {
		m.logs.Append(LogEntry{Text: fmt.Sprintf("line %02d", i)})
	}
	m.refreshViewport()

	updated, _ := m.Update(tea.MouseWheelMsg(tea.Mouse{Button: tea.MouseWheelUp}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "f"}))
	m = updated.(Model)

	if !m.follow[tabAll] {
		t.Fatal("f should restore follow")
	}
	if !m.viewport.AtBottom() {
		t.Fatalf("f left viewport at offset %d", m.viewport.YOffset())
	}
}

func TestHomeAndEndControlLogPosition(t *testing.T) {
	m := stageTwoModel(80, 12)
	for i := range 30 {
		m.logs.Append(LogEntry{Text: fmt.Sprintf("line %02d", i)})
	}
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyHome}))
	m = updated.(Model)
	if m.follow[tabAll] || !m.viewport.AtTop() {
		t.Fatalf("home follow=%t offset=%d", m.follow[tabAll], m.viewport.YOffset())
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnd}))
	m = updated.(Model)
	if !m.follow[tabAll] || !m.viewport.AtBottom() {
		t.Fatalf("end follow=%t offset=%d", m.follow[tabAll], m.viewport.YOffset())
	}
}

func TestViewEnablesMouseCellMotion(t *testing.T) {
	m := stageTwoModel(80, 24)
	if got := m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Fatalf("mouse mode = %v, want cell motion", got)
	}
}

func TestRemoteTCPAttachExplainsWhyUnavailable(t *testing.T) {
	backend := &fakeBackend{}
	m := NewModel(backend, true)
	m.selected = "web"

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "a"}))
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("remote attach should not return a command")
	}
	if backend.connectionName != "" {
		t.Fatalf("remote attach requested connection for %q", backend.connectionName)
	}
	if m.status != "interactive attach unavailable over remote TCP" {
		t.Fatalf("status = %q", m.status)
	}
}

func TestAAttachesSelectedProcess(t *testing.T) {
	backend := &fakeBackend{}
	m := NewModel(backend, false)
	m.selected = "worker"

	_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "a"}))
	if cmd == nil {
		t.Fatal("a should request attach information")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("attach command returned no message")
	}
	if backend.connectionName != "worker" {
		t.Fatalf("connection requested for %q, want worker", backend.connectionName)
	}
}

func TestEnterFocusesLogsAndEscReturnsToProcesses(t *testing.T) {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if !m.logsFocused {
		t.Fatal("Enter should focus logs")
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)
	if m.logsFocused {
		t.Fatal("Esc should return focus to processes")
	}
}

func TestEscInSidebarClearsSearchAndFilter(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logsFocused = false
	m.logs.Append(LogEntry{Process: "web", Text: "keep alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "drop beta"})
	m.search.query = "alpha"
	m.search.filter = true
	m.refreshViewport()
	if strings.Contains(m.viewport.View(), "beta") {
		t.Fatal("precondition: filter should hide beta")
	}

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)

	if m.logsFocused {
		t.Fatal("Esc in sidebar should stay on processes")
	}
	if m.search.query != "" || m.search.filter {
		t.Fatalf("Esc did not clear search: %#v", m.search)
	}
	if !strings.Contains(m.viewport.View(), "beta") {
		t.Fatalf("Esc did not restore unfiltered lines: %q", m.viewport.View())
	}
}

func TestLogsFocusRoutesVerticalKeysToViewport(t *testing.T) {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)
	for i := range 40 {
		m.logs.Append(LogEntry{Process: "web", Text: fmt.Sprintf("line %02d", i)})
	}
	m.selected = "web"
	m.follow["web"] = true
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if !m.logsFocused {
		t.Fatal("Enter should focus logs")
	}
	last := len(m.visibleEntries()) - 1
	if m.cursorLines["web"] != last {
		t.Fatalf("cursor = %d, want last line %d", m.cursorLines["web"], last)
	}
	before := m.viewport.YOffset()
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("logs mode up changed process to %q", m.selected)
	}
	if m.follow["web"] {
		t.Fatal("logs mode up should pause follow")
	}
	if got := m.cursorLines["web"]; got != last-1 {
		t.Fatalf("cursor = %d, want %d", got, last-1)
	}
	if got := m.viewport.YOffset(); got != before {
		t.Fatalf("logs mode up offset = %d, want unchanged %d", got, before)
	}
}

func TestCompactProcessModeCyclesWithJK(t *testing.T) {
	m := stageTwoModel(80, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	indexProcesses(&m)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "j"}))
	m = updated.(Model)
	if m.selected != "web" {
		t.Fatalf("compact j selected %q, want web", m.selected)
	}
}

func TestWrapToggleAndHorizontalPan(t *testing.T) {
	m := stageTwoModel(80, 12)
	m.logs.Append(LogEntry{Process: "web", Text: strings.Repeat("abcdefghij", 20)})
	m.logsFocused = true
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "l"}))
	m = updated.(Model)
	if m.viewport.XOffset() == 0 {
		t.Fatal("right pan should increase x offset when wrap is off")
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "w"}))
	m = updated.(Model)
	if !m.softWrap || !m.viewport.SoftWrap {
		t.Fatal("w should enable soft wrap")
	}
	if m.viewport.XOffset() != 0 {
		t.Fatalf("enabling wrap should reset x offset, got %d", m.viewport.XOffset())
	}
	if m.status != "wrap on" {
		t.Fatalf("status = %q, want wrap on", m.status)
	}

	before := m.viewport.XOffset()
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "l"}))
	m = updated.(Model)
	if m.viewport.XOffset() != before {
		t.Fatal("horizontal pan should be a no-op while wrap is on")
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "w"}))
	m = updated.(Model)
	if m.softWrap || m.viewport.SoftWrap {
		t.Fatal("w should disable soft wrap")
	}
	if m.status != "wrap off" {
		t.Fatalf("status = %q, want wrap off", m.status)
	}
}

func TestMouseClickFocusesLogPane(t *testing.T) {
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}}
	indexProcesses(&m)
	m.logsFocused = false

	updated, _ := m.Update(tea.MouseClickMsg(tea.Mouse{
		X:      processListWidth + 2,
		Y:      5,
		Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if !m.logsFocused {
		t.Fatal("click in logs region should focus logs")
	}

	updated, _ = m.Update(tea.MouseClickMsg(tea.Mouse{
		X:      2,
		Y:      3,
		Button: tea.MouseLeft,
	}))
	m = updated.(Model)
	if m.logsFocused {
		t.Fatal("click in process list should return to process mode")
	}
}

func TestRestartDisabledOnAll(t *testing.T) {
	m := testModel()
	m.selected = tabAll
	updated, cmd := m.controlSelected(controlActionRestart)
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("expected no command on All tab")
	}
	if !strings.Contains(m.status, "disabled") {
		t.Fatalf("status: %q", m.status)
	}
}

func TestIngestUpdatesUnread(t *testing.T) {
	m := testModel()
	m.processes = []protocol.ProcessSnapshot{{Name: "web", State: protocol.ProcessStateRunning}}
	m.procIndex["web"] = 0
	m.selected = "worker"

	m.ingestEvent(protocol.Event{
		Seq:     1,
		Type:    protocol.EventTypeLog,
		Process: "web",
		Log:     &protocol.LogPayload{Line: "hi"},
	}, false)

	if m.unread["web"] != 1 {
		t.Fatalf("unread=%d", m.unread["web"])
	}
	if len(m.logs.Entries("", "")) != 1 || len(m.logs.Entries("web", "")) != 1 {
		t.Fatalf("entries all=%d web=%d", len(m.logs.Entries("", "")), len(m.logs.Entries("web", "")))
	}
}

func TestModelUsesInjectedBackendForControl(t *testing.T) {
	backend := &fakeBackend{
		controlResult: protocol.ControlResult{OK: true, Action: controlActionRestart, Process: "web"},
	}
	m := NewModel(backend, false)
	m.selected = "web"

	_, cmd := m.controlSelected(controlActionRestart)
	if cmd == nil {
		t.Fatal("expected control command")
	}
	msg := cmd()
	if backend.controlAction != controlActionRestart || backend.controlName != "web" {
		t.Fatalf("control = %q %q", backend.controlAction, backend.controlName)
	}
	if result, ok := msg.(controlResultMsg); !ok || !result.OK {
		t.Fatalf("message = %#v", msg)
	}
}

func TestIngestPreservesTimestampStateAndANSISafeText(t *testing.T) {
	m := testModel()
	m.processes = []protocol.ProcessSnapshot{{Name: "web", State: protocol.ProcessStateStarting}}
	m.procIndex["web"] = 0
	timestamp := time.Date(2026, 7, 25, 12, 34, 56, 0, time.UTC)

	m.ingestEvent(protocol.Event{
		Seq:       1,
		Timestamp: timestamp,
		Type:      protocol.EventTypeLog,
		Process:   "web",
		Log:       &protocol.LogPayload{Line: "\x1b[31mhello\x1b[0m\x1b]0;title\x07"},
	}, false)
	m.ingestEvent(protocol.Event{
		Seq:       2,
		Timestamp: timestamp.Add(time.Second),
		Type:      protocol.EventTypeState,
		Process:   "web",
		State: &protocol.StatePayload{
			State:    protocol.ProcessStateExited,
			PID:      123,
			ExitCode: intPointer(7),
		},
	}, true)

	entries := m.logs.Entries("web", "")
	if len(entries) != 2 {
		t.Fatalf("entries = %#v", entries)
	}
	if entries[0].Seq != 1 || !entries[0].Timestamp.Equal(timestamp) ||
		entries[0].Kind != LogEntryLog || entries[0].Text != "\x1b[31mhello\x1b[0m" {
		t.Fatalf("log entry = %#v", entries[0])
	}
	if entries[1].Kind != LogEntryState || entries[1].Text != "[exited (exit 7)]" {
		t.Fatalf("state entry = %#v", entries[1])
	}
	if entries[1].State == nil || entries[1].State.State != protocol.ProcessStateExited ||
		entries[1].State.PID != 123 || entries[1].State.ExitCode == nil || *entries[1].State.ExitCode != 7 {
		t.Fatalf("structured state = %#v", entries[1].State)
	}
	if m.processes[0].State != protocol.ProcessStateStarting || m.processes[0].PID != 0 ||
		m.processes[0].ExitCode != nil {
		t.Fatalf("state event overwrote authoritative snapshot: %#v", m.processes[0])
	}
}

func TestProcessViewSuppressesProcessPrefix(t *testing.T) {
	m := testModel()
	m.ingestEvent(protocol.Event{
		Seq:     1,
		Type:    protocol.EventTypeLog,
		Process: "web",
		Log:     &protocol.LogPayload{Line: "hello"},
	}, false)

	m.refreshViewport()
	if got := m.viewport.View(); !strings.Contains(got, "web | hello") {
		t.Fatalf("all view = %q", got)
	}

	m.selected = "web"
	m.follow["web"] = true
	m.refreshViewport()
	got := m.viewport.View()
	if strings.Contains(got, "web |") || !strings.Contains(got, "hello") {
		t.Fatalf("process view = %q", got)
	}
}

func TestPausedViewportKeepsAnchorDuringEviction(t *testing.T) {
	m := testModel()
	m.logs = NewLogBuffer(3, 1024)
	m.viewport.SetHeight(1)
	for seq, text := range []string{"one", "two", "three"} {
		m.ingestEvent(protocol.Event{
			Seq:     uint64(seq + 1),
			Type:    protocol.EventTypeLog,
			Process: "web",
			Log:     &protocol.LogPayload{Line: text},
		}, false)
	}
	m.refreshViewport()
	m.follow[tabAll] = false
	m.viewport.SetYOffset(1)

	m.ingestEvent(protocol.Event{
		Seq:     4,
		Type:    protocol.EventTypeLog,
		Process: "web",
		Log:     &protocol.LogPayload{Line: "four"},
	}, false)
	updated, _ := m.Update(flushLogsMsg{})
	m = updated.(Model)

	if m.viewport.YOffset() != 0 {
		t.Fatalf("offset = %d", m.viewport.YOffset())
	}
	if got := m.viewport.View(); !strings.Contains(got, "two") {
		t.Fatalf("viewport = %q", got)
	}
	if m.follow[tabAll] {
		t.Fatal("expected follow to remain paused")
	}
}

func TestPausedViewportKeepsPerStreamAnchorDuringEviction(t *testing.T) {
	m := testModel()
	m.logs = NewLogBuffer(5, 1024)
	m.viewport.SetHeight(1)
	m.processes = []protocol.ProcessSnapshot{{Name: "web"}, {Name: "worker"}}
	m.procIndex["web"] = 0
	m.procIndex["worker"] = 1
	m.follow["web"] = false
	m.follow["worker"] = true

	for seq, event := range []struct {
		process string
		text    string
	}{
		{process: "web", text: "web one"},
		{process: "web", text: "web two"},
		{process: "web", text: "web three"},
		{process: "web", text: "web four"},
		{process: "worker", text: "worker one"},
	} {
		m.ingestEvent(protocol.Event{
			Seq:     uint64(seq + 1),
			Type:    protocol.EventTypeLog,
			Process: event.process,
			Log:     &protocol.LogPayload{Line: event.text},
		}, false)
	}

	m.selected = "web"
	m.refreshViewport()
	m.viewport.SetYOffset(2)
	if got := m.viewport.View(); !strings.Contains(got, "web three") {
		t.Fatalf("initial viewport = %q", got)
	}

	m.selectTab("worker")
	m.refreshViewport()
	m.ingestEvent(protocol.Event{
		Seq:     6,
		Type:    protocol.EventTypeLog,
		Process: "worker",
		Log:     &protocol.LogPayload{Line: "worker two"},
	}, false)
	updated, _ := m.Update(flushLogsMsg{})
	m = updated.(Model)

	m.selectTab("web")
	m.refreshViewport()
	if m.viewport.YOffset() != 1 {
		t.Fatalf("web offset = %d, want 1", m.viewport.YOffset())
	}
	if got := m.viewport.View(); !strings.Contains(got, "web three") {
		t.Fatalf("restored viewport = %q", got)
	}
}

func TestBurstFramesCoalesceViewportFlush(t *testing.T) {
	m := testModel()
	m.refreshViewport()

	updated, firstCmd := m.Update(frameMsg(protocol.WatchFrame{
		Type: protocol.WatchFrameEvent,
		Event: &protocol.Event{
			Seq:     1,
			Type:    protocol.EventTypeLog,
			Process: "web",
			Log:     &protocol.LogPayload{Line: "one"},
		},
	}))
	m = updated.(Model)
	if firstCmd == nil || !m.flushPending {
		t.Fatal("expected one scheduled flush")
	}
	if strings.Contains(m.viewport.View(), "one") {
		t.Fatal("viewport refreshed before flush")
	}

	updated, secondCmd := m.Update(frameMsg(protocol.WatchFrame{
		Type: protocol.WatchFrameEvent,
		Event: &protocol.Event{
			Seq:     2,
			Type:    protocol.EventTypeLog,
			Process: "web",
			Log:     &protocol.LogPayload{Line: "two"},
		},
	}))
	m = updated.(Model)
	if secondCmd != nil {
		t.Fatal("expected burst to reuse scheduled flush")
	}

	updated, _ = m.Update(flushLogsMsg{})
	m = updated.(Model)
	if m.flushPending {
		t.Fatal("expected flush to clear pending state")
	}
	got := m.viewport.View()
	if !strings.Contains(got, "one") || !strings.Contains(got, "two") {
		t.Fatalf("viewport = %q", got)
	}
}

func TestQuitConfirm(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "q"}))
	m = updated.(Model)
	if m.overlay.kind != overlayConfirmation {
		t.Fatal("expected quit confirm")
	}
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "n"}))
	m = updated.(Model)
	if m.overlay.kind != overlayNone {
		t.Fatal("expected cancel")
	}
}

func TestQuitConfirmCtrlC(t *testing.T) {
	m := testModel()
	ctrlC := tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl})

	updated, _ := m.Update(ctrlC)
	m = updated.(Model)
	if m.overlay.kind != overlayConfirmation || m.overlay.confirmation.command != commandQuit {
		t.Fatalf("expected quit confirm, got kind=%v cmd=%q", m.overlay.kind, m.overlay.confirmation.command)
	}
	if m.quitting {
		t.Fatal("first Ctrl-C should only open confirm")
	}

	updated, cmd := m.Update(ctrlC)
	m = updated.(Model)
	if !m.quitting {
		t.Fatal("second Ctrl-C should confirm quit")
	}
	if m.overlay.kind != overlayNone {
		t.Fatal("expected confirm overlay closed")
	}
	if cmd == nil {
		t.Fatal("expected quit cmd")
	}
}

func TestCtrlCDoesNotConfirmNonQuit(t *testing.T) {
	m := testModel()
	m.openConfirmation(commandStopSelected, "web", "Stop web? [y/N]", false)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))
	m = updated.(Model)
	if m.overlay.kind != overlayConfirmation {
		t.Fatal("Ctrl-C should leave non-quit confirmation open")
	}
	if m.quitting {
		t.Fatal("Ctrl-C must not quit from stop confirmation")
	}
}

func TestDetachQuitsUI(t *testing.T) {
	m := testModel()
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "d"}))
	m = updated.(Model)
	if !m.detached {
		t.Fatal("expected detached")
	}
	if cmd == nil {
		t.Fatal("expected quit cmd")
	}
}

func TestReconnectUsesLastSeq(t *testing.T) {
	m := testModel()
	m.lastSeq = 9
	m.connected = false
	updated, cmd := m.Update(reconnectMsg{})
	m = updated.(Model)
	if !m.connecting {
		t.Fatal("expected connecting")
	}
	if cmd == nil {
		t.Fatal("expected watch cmd")
	}
}

func TestSmallTerminalView(t *testing.T) {
	m := testModel()
	m.width = 10
	m.height = 5
	v := m.View()
	if !strings.Contains(v.Content, "too small") {
		t.Fatalf("view: %q", v.Content)
	}
}

func TestGoldenMainView(t *testing.T) {
	m := testModel()
	m.title = "demo"
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 1, State: protocol.ProcessStateRunning},
		{Name: "worker", PID: 2, State: protocol.ProcessStateRunning},
	}
	for i, p := range m.processes {
		m.procIndex[p.Name] = i
		m.follow[p.Name] = true
	}
	m.logs.Append(LogEntry{Process: "web", Text: "hello", Kind: LogEntryLog})
	m.logs.Append(LogEntry{Process: "worker", Text: "world", Kind: LogEntryLog})
	m.status = "restart web ok"
	m.statusUntil = time.Now().Add(time.Hour)
	m.refreshViewport()

	content := ansi.Strip(m.View().Content)
	for _, want := range []string{"[All]", "web", "worker", "demo", "follow", "restart web ok"} {
		if !strings.Contains(content, want) {
			t.Fatalf("missing %q in:\n%s", want, content)
		}
	}
}

func TestProcessSwitcherFilter(t *testing.T) {
	m := testModel()
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web"},
		{Name: "worker"},
		{Name: "css"},
	}
	m.openOverlay(overlayProcessSwitcher)
	m.overlay.input.SetValue("w")
	filtered := m.processMatches()
	if len(filtered) != 2 {
		t.Fatalf("filtered=%v", filtered)
	}
}
