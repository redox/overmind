package tui

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	keypkg "charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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
	pendingEvicted map[string]int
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
		backend:        backend,
		ctx:            ctx,
		cancel:         cancel,
		follow:         map[string]bool{tabAll: true},
		unread:         map[string]int{},
		logs:           NewLogBuffer(defaultLogMaxEntries, defaultLogMaxBytes),
		pendingEvicted: map[string]int{},
		scrollOffsets:  map[string]int{},
		cursorLines:    map[string]int{},
		procIndex:      map[string]int{},
		viewport:       vp,
		overlay:        newOverlayState(),
		connecting:     true,
		focused:        true,
		remoteTCP:      remoteTCP,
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
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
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

	return m, nil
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

	evicted := m.logs.Append(LogEntry{
		Seq:       e.Seq,
		Timestamp: e.Timestamp,
		Process:   process,
		Text:      text,
		Kind:      kind,
		State:     state,
	})
	for _, entry := range evicted {
		m.pendingEvicted[tabAll]++
		m.pendingEvicted[entry.Process]++
	}

	if process != "" && process != "system" {
		if !historical && process != m.selected {
			m.unread[process]++
		}
	}
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.overlay.kind != overlayNone {
		return m.handleOverlayKey(msg)
	}

	switch {
	case keypkg.Matches(msg, globalKeys.Quit):
		m.openConfirmation(commandQuit, "", "Quit Overmind and stop all processes? [y/N]", false)
		return m, nil
	case keypkg.Matches(msg, globalKeys.Detach):
		return m.detach()
	case keypkg.Matches(msg, globalKeys.Help):
		return m, m.openOverlay(overlayHelp)
	case keypkg.Matches(msg, globalKeys.NextStream):
		m.cycleTab(1)
		m.refreshViewport()
		return m, nil
	case keypkg.Matches(msg, globalKeys.PreviousStream):
		m.cycleTab(-1)
		m.refreshViewport()
		return m, nil
	case keypkg.Matches(msg, globalKeys.ProcessSwitcher):
		return m, m.openOverlay(overlayProcessSwitcher)
	case keypkg.Matches(msg, globalKeys.Search):
		return m, m.openOverlayMode(overlaySearch, false)
	case keypkg.Matches(msg, globalKeys.Filter):
		return m, m.openOverlayMode(overlaySearch, true)
	case keypkg.Matches(msg, globalKeys.CommandPalette):
		return m, m.openOverlay(overlayCommandPalette)
	case keypkg.Matches(msg, workspaceKeys.Next):
		m.navigateSearch(1)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Previous):
		m.navigateSearch(-1)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Follow):
		m.follow[m.selected] = true
		m.unread[m.selected] = 0
		m.refreshViewport()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.FocusLogs):
		m.focusLogs()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.BlurLogs):
		if m.selection.active() {
			m.clearSelection()
			return m, nil
		}
		if m.logsFocused {
			m.logsFocused = false
			return m, nil
		}
		if m.search.query != "" || m.search.filter {
			m.search = searchState{}
			m.refreshViewport()
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Yank), keypkg.Matches(msg, workspaceKeys.Copy):
		if m.selection.active() {
			return m.yankSelection()
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Visual):
		if m.logsFocused {
			m.beginVisualSelection(selectionVisual)
			return m, nil
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.VisualLine):
		if m.logsFocused {
			m.beginVisualSelection(selectionVisualLine)
			return m, nil
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Wrap):
		m.toggleSoftWrap()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Up):
		if !m.logsFocused {
			m.cycleTab(-1)
			m.refreshViewport()
			return m, nil
		}
		if m.selection.active() {
			m.extendSelectionByLines(-1)
			return m, nil
		}
		m.moveLogCursor(-1)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Down):
		if !m.logsFocused {
			m.cycleTab(1)
			m.refreshViewport()
			return m, nil
		}
		if m.selection.active() {
			m.extendSelectionByLines(1)
			return m, nil
		}
		m.moveLogCursor(1)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Left):
		if m.selection.active() && m.selection.kind != selectionVisualLine {
			m.extendSelectionByCols(-1)
			return m, nil
		}
		if m.logsFocused && !m.softWrap {
			m.viewport.ScrollLeft(6)
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Right):
		if m.selection.active() && m.selection.kind != selectionVisualLine {
			m.extendSelectionByCols(1)
			return m, nil
		}
		if m.logsFocused && !m.softWrap {
			m.viewport.ScrollRight(6)
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.PageUp):
		if m.logsFocused {
			if m.selection.active() {
				m.extendSelectionByLines(-max(1, m.viewport.Height()/2))
				return m, nil
			}
			m.moveLogCursor(-max(1, m.viewport.Height()/2))
			return m, nil
		}
		m.follow[m.selected] = false
		m.viewport.ScrollUp(m.viewport.Height() / 2)
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.PageDown):
		if m.logsFocused {
			if m.selection.active() {
				m.extendSelectionByLines(max(1, m.viewport.Height()/2))
				return m, nil
			}
			m.moveLogCursor(max(1, m.viewport.Height()/2))
			return m, nil
		}
		m.follow[m.selected] = false
		m.viewport.ScrollDown(m.viewport.Height() / 2)
		m.resumeFollowIfAtBottom()
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Home):
		if m.logsFocused {
			if m.selection.active() {
				m.extendSelectionToLine(0)
				return m, nil
			}
			m.moveLogCursorTo(0)
			return m, nil
		}
		m.follow[m.selected] = false
		m.viewport.GotoTop()
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.End):
		if m.logsFocused {
			if m.selection.active() {
				m.extendSelectionToLine(-1)
				return m, nil
			}
			m.moveLogCursorTo(-1)
			return m, nil
		}
		m.viewport.GotoBottom()
		m.resumeFollowIfAtBottom()
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Restart):
		return m.controlSelected(controlActionRestart)
	case keypkg.Matches(msg, workspaceKeys.Stop):
		process, ok := m.selectedProcess()
		if !ok {
			m.setStatus("stop disabled on All tab")
			return m, nil
		}
		if !processCanStop(process.State) {
			m.setStopUnavailableStatus(process.Name, process, true)
			return m, nil
		}
		m.openConfirmation(commandStopSelected, m.selected, fmt.Sprintf("Stop %s? [y/N]", m.selected), false)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Kill):
		if _, ok := m.selectedProcess(); !ok {
			m.setStatus("kill disabled on All tab")
			return m, nil
		}
		m.openConfirmation(commandKillSelected, m.selected, fmt.Sprintf("Kill %s? [y/N]", m.selected), false)
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Attach):
		return m.attachSelected()
	}

	return m, nil
}

func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if m.overlay.kind != overlayNone {
		return m, nil
	}

	const wheelDelta = 3
	if m.logsFocused {
		switch msg.Button {
		case tea.MouseWheelUp:
			m.moveLogCursor(-wheelDelta)
		case tea.MouseWheelDown:
			m.moveLogCursor(wheelDelta)
		}
		return m, nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		m.follow[m.selected] = false
		m.viewport.ScrollUp(wheelDelta)
	case tea.MouseWheelDown:
		m.follow[m.selected] = false
		m.viewport.ScrollDown(wheelDelta)
		m.resumeFollowIfAtBottom()
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
	return m, nil
}

func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || m.overlay.kind != overlayNone ||
		m.width < minWidth || m.height < minHeight {
		return m, nil
	}

	if localX, localY, ok := screenToLogsLocal(m.width, m.height, msg.X, msg.Y); ok {
		m.beginMouseSelection(localX, localY)
		return m, nil
	}

	if m.width >= wideLayoutBreakpoint {
		if msg.X < 0 || msg.X >= processListWidth {
			return m, nil
		}
		m.clearSelection()
		m.logsFocused = false
		workspaceRow := msg.Y - 1
		workspaceHeight := max(1, m.height-3)
		switch {
		case workspaceRow == 1:
			m.selectTab(tabAll)
		case workspaceRow >= 2:
			processIndex := workspaceRow - 2
			visibleProcesses := len(m.processes)
			if len(m.processes)+2 > workspaceHeight {
				visibleProcesses = max(0, workspaceHeight-3)
			}
			if processIndex < 0 || processIndex >= visibleProcesses {
				return m, nil
			}
			m.selectTab(m.processes[processIndex].Name)
		default:
			return m, nil
		}
		m.refreshViewport()
		return m, nil
	}

	if msg.Y != 1 || msg.X < 0 {
		return m, nil
	}
	m.clearSelection()
	m.logsFocused = false
	x := 0
	t := newTheme(m.darkBackground)
	for _, id := range m.visibleCompactTabIDs() {
		label := id
		if id == tabAll {
			label = "All"
		}
		width := ansi.StringWidth(m.tabLabel(t, id, label))
		if msg.X >= x && msg.X < x+width {
			m.selectTab(id)
			m.refreshViewport()
			return m, nil
		}
		x += width + 1
	}
	return m, nil
}

func (m Model) handleMouseMotion(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	if !m.selection.dragging || msg.Button != tea.MouseLeft || m.overlay.kind != overlayNone {
		return m, nil
	}
	localX, localY, ok := screenToLogsLocal(m.width, m.height, msg.X, msg.Y)
	if !ok {
		return m, nil
	}
	m.updateMouseSelection(localX, localY)
	return m, nil
}

func (m Model) handleMouseRelease(msg tea.MouseReleaseMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || !m.selection.dragging {
		return m, nil
	}
	if localX, localY, ok := screenToLogsLocal(m.width, m.height, msg.X, msg.Y); ok {
		m.updateMouseSelection(localX, localY)
	}
	m.selection.dragging = false
	if m.selection.anchor == m.selection.cursor {
		// click without drag: keep line cursor, drop empty selection
		m.cursorLines[m.selected] = m.selection.cursor.line
		m.clearSelection()
		m.refreshViewport()
		return m, nil
	}
	m.refreshViewport()
	return m, nil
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
	if m.viewportStream == m.selected {
		m.scrollOffsets[m.selected] = m.viewport.YOffset()
	}
	m.selected = name
	m.unread[name] = 0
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
	offset := m.scrollOffsets[m.selected]
	if m.viewportStream == m.selected {
		offset = m.viewport.YOffset()
	}
	m.refreshSearchMatches()
	t := newTheme(m.darkBackground)
	entries := m.visibleEntries()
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
	}
	m.viewport.SetContentLines(lines)
	m.syncViewportCursorGutter(t)
	if m.follow[m.selected] {
		m.viewport.GotoBottom()
		if len(entries) > 0 {
			m.cursorLines[m.selected] = len(entries) - 1
		}
	} else {
		m.viewport.SetYOffset(max(0, offset-m.pendingEvicted[m.selected]))
		m.clampLogCursor(len(entries))
		if m.logsFocused && len(entries) > 0 {
			idx := m.cursorLines[m.selected]
			m.viewport.EnsureVisible(idx, 0, m.viewport.Width())
		}
	}
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
	m.viewportStream = m.selected
	delete(m.pendingEvicted, m.selected)
}

func (m *Model) focusLogs() {
	m.logsFocused = true
	m.ensureLogCursor()
	m.refreshViewport()
}

func (m *Model) ensureLogCursor() {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		m.cursorLines[m.selected] = -1
		return
	}
	if m.cursorLines[m.selected] < 0 {
		m.cursorLines[m.selected] = len(entries) - 1
	}
}

func (m *Model) clampLogCursor(entryCount int) {
	if entryCount == 0 {
		m.cursorLines[m.selected] = -1
		return
	}
	idx := m.cursorLines[m.selected]
	if idx < 0 {
		idx = entryCount - 1
	}
	if idx >= entryCount {
		idx = entryCount - 1
	}
	m.cursorLines[m.selected] = idx
}

func (m *Model) moveLogCursor(delta int) {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		return
	}
	m.ensureLogCursor()
	idx := m.cursorLines[m.selected] + delta
	idx = max(0, min(idx, len(entries)-1))
	m.cursorLines[m.selected] = idx
	m.follow[m.selected] = false
	m.resumeFollowIfAtBottom()
	m.refreshViewport()
	m.viewport.EnsureVisible(idx, 0, m.viewport.Width())
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m *Model) moveLogCursorTo(index int) {
	entries := m.visibleEntries()
	if len(entries) == 0 {
		return
	}
	if index < 0 {
		index = len(entries) - 1
	}
	index = max(0, min(index, len(entries)-1))
	m.cursorLines[m.selected] = index
	m.follow[m.selected] = false
	m.resumeFollowIfAtBottom()
	m.refreshViewport()
	m.viewport.EnsureVisible(index, 0, m.viewport.Width())
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

// resumeFollowIfAtBottom resumes follow and clears unread when the view is
// pinned to the latest log content for the current stream.
func (m *Model) resumeFollowIfAtBottom() {
	if !m.atLogBottom() {
		return
	}
	m.follow[m.selected] = true
	m.unread[m.selected] = 0
}

func (m *Model) atLogBottom() bool {
	if m.logsFocused {
		entries := m.visibleEntries()
		return len(entries) > 0 && m.cursorLines[m.selected] == len(entries)-1
	}
	return m.viewport.AtBottom()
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
