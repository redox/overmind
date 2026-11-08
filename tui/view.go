package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type styledSegment struct {
	text  string
	style lipgloss.Style
}

func (m Model) View() tea.View {
	if m.width > 0 && (m.width < minWidth || m.height < minHeight) {
		v := tea.NewView(fmt.Sprintf(
			"Terminal too small (%dx%d). Need at least %dx%d.",
			m.width, m.height, minWidth, minHeight,
		))
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
		return v
	}

	t := newTheme(m.darkBackground)
	workspaceHeight := max(1, m.height-3)
	content := strings.Join([]string{
		m.renderTopBar(t),
		m.renderWorkspace(t, workspaceHeight),
		m.renderStatusBar(t),
		m.renderContextFooter(t),
	}, "\n")
	content = fitBlock(content, m.width, m.height)
	if t.noColor {
		content = ansi.Strip(content)
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.ReportFocus = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) renderTopBar(t theme) string {
	title := m.title
	if title == "" {
		title = "overmind"
	}
	connection, connectionStyle := t.connectionParts(m.connected, m.connecting)
	return renderStyledJoin(
		t.topBar,
		[]styledSegment{
			{text: "OVERMIND", style: t.title},
			{text: " · ", style: t.subtle},
			{text: title},
		},
		[]styledSegment{{text: connection, style: connectionStyle}},
		m.width,
	)
}

func (m Model) renderWorkspace(t theme, height int) string {
	content := m.workspaceContent()
	if m.width >= wideLayoutBreakpoint {
		sidebarWidth := processListWidth
		logWidth := max(1, m.width-sidebarWidth-1)
		sidebar := fitBlock(m.renderProcessList(t, sidebarWidth, height), sidebarWidth, height)
		logs := fitBlock(content, logWidth, height)
		base := joinColumns(sidebar, t.borderGlyph(m.focused && m.logsFocused), logs, sidebarWidth, logWidth, height)
		return m.renderOverlay(t, base, m.width, height)
	}

	if height == 1 {
		base := fitBlock(m.renderCompactTabs(t, m.width), m.width, height)
		return m.renderOverlay(t, base, m.width, height)
	}
	tabs := m.renderCompactTabs(t, m.width)
	logs := fitBlock(content, m.width, height-1)
	base := tabs + "\n" + logs
	return m.renderOverlay(t, base, m.width, height)
}

func (m Model) workspaceContent() string {
	return m.viewport.View()
}

func (m Model) renderCompactTabs(t theme, width int) string {
	ids := m.visibleCompactTabIDs()
	parts := make([]string, 0, len(ids)+1)
	for _, id := range ids {
		label := id
		if id == tabAll {
			label = "All"
		}
		parts = append(parts, m.tabLabel(t, id, label))
	}

	overflow := len(m.processes) - (len(ids) - 1)
	if overflow > 0 {
		parts = append(parts, t.subtle.Render(fmt.Sprintf("+%d", overflow)))
	}

	return padDisplay(strings.Join(parts, " "), width)
}

func (m Model) visibleCompactTabIDs() []string {
	ids := []string{tabAll}
	shown := map[string]bool{}
	for _, name := range m.recent {
		if _, ok := m.procIndex[name]; ok {
			ids = append(ids, name)
			shown[name] = true
		}
	}
	for _, p := range m.processes {
		if len(ids) >= maxRecent+1 {
			break
		}
		if !shown[p.Name] {
			ids = append(ids, p.Name)
			shown[p.Name] = true
		}
	}
	return ids
}

func (m Model) tabLabel(t theme, id, label string) string {
	segments := []styledSegment{{text: label}}
	if idx, ok := m.procIndex[id]; ok {
		segments[0].style = t.processStyle(m.processes[idx].Color)
	}
	unread := m.unread[id]
	if unread > 0 && id != m.selected {
		segments = append(segments, styledSegment{
			text:  " •",
			style: t.unread,
		})
	}
	if id == m.selected {
		segments = append(
			[]styledSegment{{text: "["}},
			append(segments, styledSegment{text: "]"})...,
		)
		if t.noColor {
			return renderStyledSegments(lipgloss.NewStyle(), segments)
		}
		if m.processPaneActive() {
			return renderStyledSegments(t.selected, segments)
		}
		return renderStyledSegments(t.selectedBlurred, segments)
	}
	return renderStyledSegments(lipgloss.NewStyle(), segments)
}

func (m Model) renderStatusBar(t theme) string {
	follow := styledSegment{text: "paused", style: t.paused}
	if m.follow[m.selected] {
		follow = styledSegment{text: "follow", style: t.subtle}
	}

	status := m.status
	if status != "" && time.Now().After(m.statusUntil) {
		status = ""
	}

	left := []styledSegment{{text: "All processes"}}
	if idx, ok := m.procIndex[m.selected]; ok {
		process := m.processes[idx]
		label, style := t.lifecycleBadgeParts(process)
		left = []styledSegment{
			{text: process.Name, style: t.processStyle(process.Color)},
			{text: " "},
			{text: label, style: style},
		}
	}
	if status != "" {
		left = append(left, styledSegment{text: " · " + status})
	}
	right := []styledSegment{follow}
	if unread := m.totalUnread(); unread > 0 {
		right = append(right, styledSegment{text: " · new logs", style: t.unread})
	}
	return renderStyledJoin(t.statusBar, left, right, m.width)
}

func (m Model) renderContextFooter(t theme) string {
	if m.selection.active() {
		nav := m.selection.label() + " · y/⌘C copy · Esc cancel"
		if m.selection.kind == selectionVisualLine {
			nav += " · j/k extend"
		} else {
			nav += " · hjkl extend"
		}
		return t.footer.Render(padDisplay(nav, m.width))
	}

	navigation := "j/k/↑↓ move process focus · Enter logs"
	if m.logsFocused {
		navigation = "j/k/↑↓ move line · ←→/h l pan · v/V select · Esc processes"
	}

	var footer string
	if m.selected == tabAll {
		footer = navigation + " · Tab switch · / search · % filter · p processes · Ctrl-P commands · w wrap · f follow · d detach · q quit · ? help"
	} else {
		footer = navigation + " · Tab switch · / search · % filter · r restart · s stop · a attach · w wrap · Ctrl-P commands · ? help"
	}
	return t.footer.Render(padDisplay(footer, m.width))
}

func (m Model) renderHelpText() string {
	navigation := "move process focus (Enter focuses logs)"
	if m.logsFocused {
		navigation = "move log line (Esc returns to processes)"
	}
	return fmt.Sprintf(helpText, navigation)
}

const helpText = `Keys:
  Tab / Shift-Tab   next / previous process
  ↑↓ / j k          %s
  ←→ / h l          pan logs horizontally (wrap off)
  PgUp/PgDn Home/End scroll and jump through logs
  Enter · Esc       focus logs · processes (clears search/filter)
  v · V             visual select · visual line select (logs focused)
  y · ⌘C*           copy selection to clipboard
  mouse drag        select and copy log text on release
  ⌘V* / Ctrl-V      paste into search, switcher, or command input
  w                 toggle line wrap
  p                 process switcher
  Ctrl-P            command palette
  / · %% · n / N    search · filter · next / previous match
  f                 resume follow (tail)
  r · s · x         restart · stop · kill selected
  a                 attach to process (tmux)
  d                 detach UI (stack keeps running)
  q / Ctrl-C        quit stack (confirm; Ctrl-C again = yes)
  ? · Esc           help · close/cancel dialog

* Cmd shortcuts work when forwarded by the terminal.
  Drag copies automatically; y also copies a selection.
  Use your terminal's Paste command in text inputs.

Command palette:
  selected: restart, stop, kill, attach
  global: restart all, stop all, timestamps, wrap, follow, detach, quit
`

func renderStyledJoin(base lipgloss.Style, left, right []styledSegment, width int) string {
	right = truncateStyledSegments(right, width)
	available := width - styledSegmentsWidth(right)
	if available <= 0 {
		return renderStyledRow(base, right, width)
	}

	left = truncateStyledSegments(left, max(0, available-1))
	gap := width - styledSegmentsWidth(left) - styledSegmentsWidth(right)
	if gap < 1 {
		gap = 1
	}
	segments := append([]styledSegment{}, left...)
	segments = append(segments, styledSegment{text: strings.Repeat(" ", gap)})
	segments = append(segments, right...)
	return renderStyledRow(base, segments, width)
}

func renderStyledRow(base lipgloss.Style, segments []styledSegment, width int) string {
	segments = truncateStyledSegments(segments, width)
	if padding := width - styledSegmentsWidth(segments); padding > 0 {
		segments = append(segments, styledSegment{text: strings.Repeat(" ", padding)})
	}
	return renderStyledSegments(base, segments)
}

func renderStyledSegments(base lipgloss.Style, segments []styledSegment) string {
	var b strings.Builder
	for _, segment := range segments {
		if segment.text == "" {
			continue
		}
		b.WriteString(segment.style.Inherit(base).Render(segment.text))
	}
	return b.String()
}

func truncateStyledSegments(segments []styledSegment, width int) []styledSegment {
	if width <= 0 {
		return nil
	}

	truncated := make([]styledSegment, 0, len(segments))
	remaining := width
	for _, segment := range segments {
		segmentWidth := ansi.StringWidth(segment.text)
		if segmentWidth <= remaining {
			truncated = append(truncated, segment)
			remaining -= segmentWidth
			continue
		}
		if remaining > 0 {
			segment.text = truncateDisplay(segment.text, remaining)
			truncated = append(truncated, segment)
		}
		break
	}
	return truncated
}

func styledSegmentsWidth(segments []styledSegment) int {
	width := 0
	for _, segment := range segments {
		width += ansi.StringWidth(segment.text)
	}
	return width
}

func joinColumns(left, separator, right string, leftWidth, rightWidth, height int) string {
	leftLines := blockLines(left, leftWidth, height)
	rightLines := blockLines(right, rightWidth, height)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = leftLines[i] + separator + rightLines[i]
	}
	return strings.Join(lines, "\n")
}

func fitBlock(content string, width, height int) string {
	return strings.Join(blockLines(content, width, height), "\n")
}

func blockLines(content string, width, height int) []string {
	if height < 1 {
		return nil
	}
	source := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	lines := make([]string, height)
	for i := range lines {
		if i < len(source) {
			lines[i] = padDisplay(source[i], width)
		} else {
			lines[i] = strings.Repeat(" ", max(0, width))
		}
	}
	return lines
}

func padDisplay(value string, width int) string {
	if width <= 0 {
		return ""
	}
	value = truncateDisplay(value, width)
	return value + strings.Repeat(" ", max(0, width-ansi.StringWidth(value)))
}

func truncateDisplay(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(value) <= width {
		return value
	}
	return ansi.Truncate(value, width, "…")
}
