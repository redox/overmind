package tui

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/redox/overmind/v2/protocol"
)

const tabAll = ""

const (
	defaultLogMaxEntries = 10_000
	defaultLogMaxBytes   = 8 << 20
	logFlushInterval     = 16 * time.Millisecond
)

type frameMsg protocol.WatchFrame
type controlResultMsg protocol.ControlResult
type errMsg struct{ err error }
type statusMsg string
type reconnectMsg struct{}
type flushLogsMsg struct{}
type attachDoneMsg struct{ err error }
type attachInfoMsg struct {
	info ConnectionInfo
	err  error
}

type watchStartedMsg struct {
	cancel context.CancelFunc
	ch     <-chan protocol.WatchFrame
	first  protocol.WatchFrame
}

// Model is the Bubble Tea TUI state.
type Model struct {
	backend Backend
	ctx     context.Context
	cancel  context.CancelFunc

	width  int
	height int

	title          string
	processes      []protocol.ProcessSnapshot
	procIndex      map[string]int
	darkBackground bool
	focused        bool // terminal window focus (Focus/Blur)
	logsFocused    bool // logs pane vs process list/tabs
	softWrap       bool
	selection      logSelection

	selected string // "" = All
	recent   []string
	follow   map[string]bool
	unread   map[string]int
	logs     *LogBuffer
	lastSeq  uint64
	viewport viewport.Model

	flushPending   bool
	renderedLogs   renderedLogView
	logAnchors     map[string]logViewAnchor
	scrollOffsets  map[string]int
	cursorLines    map[string]int // index into visibleEntries(); -1 = unset
	viewportStream string

	connected      bool
	connecting     bool
	overlay        overlayState
	search         searchState
	showTimestamps bool
	status         string
	statusUntil    time.Time
	remoteTCP      bool
	quitting       bool
	detached       bool

	watchCancel context.CancelFunc
	watchCh     <-chan protocol.WatchFrame
}

// NewModel constructs a UI model. remoteTCP disables interactive attach.
func NewModel(backend Backend, remoteTCP bool) Model {
	ctx, cancel := context.WithCancel(context.Background())
	vp := viewport.New(viewport.WithWidth(80), viewport.WithHeight(20))
	return Model{
		backend:       backend,
		ctx:           ctx,
		cancel:        cancel,
		follow:        map[string]bool{tabAll: true},
		unread:        map[string]int{},
		logs:          NewLogBuffer(defaultLogMaxEntries, defaultLogMaxBytes),
		logAnchors:    map[string]logViewAnchor{},
		scrollOffsets: map[string]int{},
		cursorLines:   map[string]int{},
		procIndex:     map[string]int{},
		viewport:      vp,
		overlay:       newOverlayState(),
		connecting:    true,
		focused:       true,
		remoteTCP:     remoteTCP,
	}
}

func (m Model) Init() tea.Cmd {
	return batchCmds(
		m.startWatch(0),
		tea.RequestBackgroundColor,
	)
}

func (m Model) startWatch(afterSeq uint64) tea.Cmd {
	backend := m.backend
	parent := m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(parent)
		ch, err := backend.Watch(ctx, afterSeq)
		if err != nil {
			cancel()
			return errMsg{err}
		}
		frame, ok := <-ch
		if !ok {
			cancel()
			return errMsg{fmt.Errorf("watch closed")}
		}
		return watchStartedMsg{cancel: cancel, ch: ch, first: frame}
	}
}

func waitFrame(ch <-chan protocol.WatchFrame) tea.Cmd {
	return func() tea.Msg {
		frame, ok := <-ch
		if !ok {
			return errMsg{fmt.Errorf("disconnected")}
		}
		return frameMsg(frame)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
		if m.flushPending {
			m.refreshViewport()
		}
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.rememberViewport()
		m.width = msg.Width
		m.height = msg.Height
		m.resizeViewport()
		m.refreshViewport()
		return m, nil

	case tea.BackgroundColorMsg:
		m.darkBackground = msg.IsDark()
		m.refreshViewport()
		return m, nil

	case tea.FocusMsg:
		m.focused = true
		m.acknowledgeActivity()
		return m, nil

	case tea.BlurMsg:
		m.focused = false
		return m, nil

	case watchStartedMsg:
		if m.watchCancel != nil {
			m.watchCancel()
		}
		m.watchCancel = msg.cancel
		m.watchCh = msg.ch
		m.connecting = false
		m.connected = true
		m.applyFrame(msg.first)
		m.refreshViewport()
		return m, waitFrame(msg.ch)

	case frameMsg:
		frame := protocol.WatchFrame(msg)
		if frame.Type == protocol.WatchFrameError {
			m.connected = false
			m.setStatus("error: " + frame.Error)
			return m, m.scheduleReconnect()
		}
		ch := m.watchCh
		m.applyFrame(frame)
		flushCmd := m.scheduleLogFlush()
		if ch != nil {
			return m, batchCmds(waitFrame(ch), flushCmd)
		}
		return m, flushCmd

	case flushLogsMsg:
		m.flushPending = false
		m.refreshViewport()
		return m, nil

	case errMsg:
		m.connected = false
		m.connecting = false
		m.setStatus(msg.err.Error())
		return m, m.scheduleReconnect()

	case reconnectMsg:
		if m.quitting || m.detached {
			return m, nil
		}
		m.connecting = true
		m.setStatus("reconnecting…")
		return m, m.startWatch(m.lastSeq)

	case controlResultMsg:
		if msg.OK {
			m.setStatus(fmt.Sprintf("%s %s ok", msg.Action, msg.Process))
		} else {
			m.setStatus(fmt.Sprintf("%s failed: %s", msg.Action, msg.Error))
		}
		return m, nil

	case statusMsg:
		m.setStatus(string(msg))
		return m, nil

	case attachDoneMsg:
		if msg.err != nil {
			m.setStatus("attach: " + msg.err.Error())
		} else {
			m.setStatus("returned from attach")
		}
		m.refreshViewport()
		return m, nil

	case attachInfoMsg:
		if msg.err != nil {
			m.setStatus("attach: " + msg.err.Error())
			return m, nil
		}
		cmd := exec.Command("tmux", "-L", msg.info.Socket, "attach", "-t", msg.info.WindowID)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return attachDoneMsg{err}
		})

	case clipboardResultMsg:
		return m.handleClipboardResult(msg)
	case clipboardPasteMsg:
		return m.handleClipboardPaste(msg)
	case tea.PasteMsg:
		return m.handleInputMessage(msg)
	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case tea.MouseMotionMsg:
		return m.handleMouseMotion(msg)

	case tea.MouseReleaseMsg:
		return m.handleMouseRelease(msg)
	}

	return m.handleInputMessage(msg)
}

func (m *Model) applyFrame(frame protocol.WatchFrame) {
	switch frame.Type {
	case protocol.WatchFrameSnapshot:
		if frame.Snapshot != nil {
			m.title = frame.Snapshot.Title
			m.processes = frame.Snapshot.Processes
			m.procIndex = map[string]int{}
			for i, p := range m.processes {
				m.procIndex[p.Name] = i
				if _, ok := m.follow[p.Name]; !ok {
					m.follow[p.Name] = true
				}
			}
			m.lastSeq = frame.Snapshot.LastSeq
		}
		for _, e := range frame.History {
			m.ingestEvent(e, true)
		}
	case protocol.WatchFrameEvent:
		if frame.Event != nil {
			m.ingestEvent(*frame.Event, false)
		}
	}
}

func (m *Model) ingestEvent(e protocol.Event, historical bool) {
	if e.Seq > m.lastSeq {
		m.lastSeq = e.Seq
	}

	process := e.Process
	var (
		text  string
		kind  LogEntryKind
		state *protocol.StatePayload
	)
	switch e.Type {
	case protocol.EventTypeLog:
		if e.Log == nil {
			return
		}
		if process == "" {
			process = "system"
		}
		text = sanitizeLine(e.Log.Line)
		kind = LogEntryLog
	case protocol.EventTypeState:
		if e.State == nil {
			return
		}
		extra := string(e.State.State)
		if e.State.ExitCode != nil {
			extra = fmt.Sprintf("%s (exit %d)", e.State.State, *e.State.ExitCode)
		}
		text = sanitizeLine(fmt.Sprintf("[%s]", extra))
		kind = LogEntryState
		stateCopy := *e.State
		if e.State.ExitCode != nil {
			exitCode := *e.State.ExitCode
			stateCopy.ExitCode = &exitCode
		}
		state = &stateCopy
		if !historical {
			if idx, ok := m.procIndex[process]; ok {
				m.processes[idx].State = stateCopy.State
				m.processes[idx].PID = stateCopy.PID
				m.processes[idx].ExitCode = stateCopy.ExitCode
			}
		}
	default:
		return
	}

	m.logs.Append(LogEntry{
		Seq:       e.Seq,
		Timestamp: e.Timestamp,
		Process:   process,
		Text:      text,
		Kind:      kind,
		State:     state,
	})
	if !historical && !m.readingStream(process) {
		m.unread[process] = 1
	}

}

func (m *Model) cycleTab(delta int) {
	names := m.tabOrder()
	if len(names) == 0 {
		return
	}
	idx := 0
	for i, n := range names {
		if n == m.selected {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(names)) % len(names)
	m.selectTab(names[idx])
}

func (m *Model) tabOrder() []string {
	names := []string{tabAll}
	for _, p := range m.processes {
		names = append(names, p.Name)
	}
	return names
}

func (m *Model) selectTab(name string) {
	m.rememberViewport()
	if m.viewportStream == m.selected {
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
	}
	m.selected = name
	if name != tabAll {
		m.pushRecent(name)
	}
	if _, ok := m.follow[name]; !ok {
		m.follow[name] = true
	}
	m.clearSelection()
}

func (m *Model) pushRecent(name string) {
	out := []string{name}
	for _, r := range m.recent {
		if r != name {
			out = append(out, r)
		}
	}
	if len(out) > maxRecent {
		out = out[:maxRecent]
	}
	m.recent = out
}

func (m *Model) setStatus(s string) {
	m.status = s
	m.statusUntil = time.Now().Add(3 * time.Second)
}

func (m *Model) toggleSoftWrap() {
	m.softWrap = !m.softWrap
	if m.softWrap {
		// Reset before enabling SoftWrap; SetXOffset is a no-op while wrap is on.
		m.viewport.SetXOffset(0)
		m.setStatus("wrap on")
	} else {
		m.setStatus("wrap off")
	}
	m.viewport.SoftWrap = m.softWrap
	m.refreshViewport()
}

func (m Model) processPaneActive() bool {
	return m.focused && !m.logsFocused
}

func (m Model) scheduleReconnect() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		return reconnectMsg{}
	})
}

func (m Model) controlSelected(action string) (tea.Model, tea.Cmd) {
	if m.selected == tabAll {
		m.setStatus(action + " disabled on All tab")
		return m, nil
	}
	return m.controlProcess(action, m.selected)
}

func (m Model) controlProcess(action, name string) (tea.Model, tea.Cmd) {
	backend := m.backend
	return m, func() tea.Msg {
		res, err := backend.Control(context.Background(), action, name)
		if err != nil {
			return statusMsg(err.Error())
		}
		return controlResultMsg(res)
	}
}

func (m Model) detach() (tea.Model, tea.Cmd) {
	m.detached = true
	if m.watchCancel != nil {
		m.watchCancel()
	}
	m.cancel()
	return m, tea.Quit
}

func (m Model) quitStack() tea.Cmd {
	backend := m.backend
	cancel := m.cancel
	return tea.Sequence(
		func() tea.Msg {
			_, _ = backend.Control(context.Background(), controlActionQuit, "")
			cancel()
			return nil
		},
		tea.Quit,
	)
}

func (m Model) attachSelected() (tea.Model, tea.Cmd) {
	if m.selected == tabAll {
		m.setStatus("select a process to attach")
		return m, nil
	}
	if m.remoteTCP {
		m.setStatus("interactive attach unavailable over remote TCP")
		return m, nil
	}
	name := m.selected
	backend := m.backend
	return m, func() tea.Msg {
		info, err := backend.GetConnection(context.Background(), name)
		return attachInfoMsg{info: info, err: err}
	}
}

func (m *Model) scheduleLogFlush() tea.Cmd {
	if m.flushPending {
		return nil
	}
	m.flushPending = true
	return tea.Tick(logFlushInterval, func(time.Time) tea.Msg {
		return flushLogsMsg{}
	})
}

func batchCmds(cmds ...tea.Cmd) tea.Cmd {
	nonNil := cmds[:0]
	for _, cmd := range cmds {
		if cmd != nil {
			nonNil = append(nonNil, cmd)
		}
	}
	switch len(nonNil) {
	case 0:
		return nil
	case 1:
		return nonNil[0]
	default:
		return tea.Batch(nonNil...)
	}
}
