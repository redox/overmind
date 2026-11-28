package tui

import (
	keypkg "charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
)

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
		m.resumeFollow()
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
		if m.selection.active() {
			m.extendSelectionByLines(-max(1, m.viewport.Height()/2))
		} else {
			m.scrollLogs(-max(1, m.viewport.Height()/2))
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.PageDown):
		if m.selection.active() {
			m.extendSelectionByLines(max(1, m.viewport.Height()/2))
		} else {
			m.scrollLogs(max(1, m.viewport.Height()/2))
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.Home):
		if m.selection.active() {
			m.extendSelectionToLine(0)
		} else {
			m.moveLogCursorTo(0)
		}
		return m, nil
	case keypkg.Matches(msg, workspaceKeys.End):
		if m.selection.active() {
			m.extendSelectionToLine(-1)
		} else {
			m.resumeFollow()
		}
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
	switch msg.Button {
	case tea.MouseWheelUp:
		m.scrollLogs(-3)
	case tea.MouseWheelDown:
		m.scrollLogs(3)
	}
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
	x, y := m.logsDragCoordinates(msg.X, msg.Y)
	m.updateMouseSelection(x, y)
	return m, nil
}

func (m Model) handleMouseRelease(msg tea.MouseReleaseMsg) (tea.Model, tea.Cmd) {
	if !m.selection.dragging {
		return m, nil
	}
	x, y := m.logsDragCoordinates(msg.X, msg.Y)
	m.updateMouseSelection(x, y)
	if m.finishMouseSelection() {
		m.setStatus("copying…")
		return m, m.copySelectionCmd()
	}
	return m, nil
}

func (m Model) logsDragCoordinates(x, y int) (int, int) {
	if m.width >= wideLayoutBreakpoint {
		return x - processListWidth - 1, y - 1
	}
	return x, y - 2
}
