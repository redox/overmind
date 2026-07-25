package tui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayProcessSwitcher
	overlaySearch
	overlayCommandPalette
	overlayConfirmation
)

type commandID string

const (
	commandRestartSelected  commandID = "restart-selected"
	commandStopSelected     commandID = "stop-selected"
	commandKillSelected     commandID = "kill-selected"
	commandRestartAll       commandID = "restart-all"
	commandStopAll          commandID = "stop-all"
	commandToggleTimestamps commandID = "toggle-timestamps"
	commandToggleWrap       commandID = "toggle-wrap"
	commandFollow           commandID = "follow"
	commandAttach           commandID = "attach"
	commandDetach           commandID = "detach"
	commandQuit             commandID = "quit"
)

type paletteCommand struct {
	id     commandID
	title  string
	detail string
}

type confirmation struct {
	command commandID
	target  string
	prompt  string
}

type overlaySnapshot struct {
	kind  overlayKind
	query string
	index int
}

type overlayState struct {
	kind         overlayKind
	input        textinput.Model
	index        int
	scroll       int
	confirmation confirmation
	previous     *overlaySnapshot
	searchQuery    string
	searchIndex    int
	searchFilter   bool
	searchAsFilter bool
}

type searchMatch struct {
	line  int
	start int
	end   int
}

type searchState struct {
	query   string
	matches []searchMatch
	current int
	filter  bool
}

func (m Model) visibleEntries() []LogEntry {
	entries := m.logs.Entries(m.selected, "")
	if !m.search.filter || m.search.query == "" {
		return entries
	}
	query := strings.ToLower(m.search.query)
	filtered := make([]LogEntry, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(strings.ToLower(stripANSI(m.plainEntryLine(entry))), query) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func (m *Model) refreshSearchMatches() {
	query := []rune(m.search.query)
	for i, r := range query {
		query[i] = unicode.ToLower(r)
	}
	m.search.matches = nil
	if len(query) == 0 {
		m.search.current = 0
		return
	}

	entries := m.visibleEntries()
	for line, entry := range entries {
		value := []rune(stripANSI(m.plainEntryLine(entry)))
		for start := 0; start+len(query) <= len(value); {
			matched := true
			for offset, want := range query {
				if unicode.ToLower(value[start+offset]) != want {
					matched = false
					break
				}
			}
			if matched {
				m.search.matches = append(m.search.matches, searchMatch{
					line: line, start: start, end: start + len(query),
				})
				start += len(query)
				continue
			}
			start++
		}
	}
	if len(m.search.matches) == 0 {
		m.search.current = 0
	} else if m.search.current >= len(m.search.matches) {
		m.search.current = len(m.search.matches) - 1
	}
}

func (m *Model) navigateSearch(delta int) {
	if m.search.query == "" {
		m.setStatus("no active search")
		return
	}
	m.refreshSearchMatches()
	if len(m.search.matches) == 0 {
		m.setStatus("no search matches")
		return
	}
	m.search.current = (m.search.current + delta + len(m.search.matches)) % len(m.search.matches)
	m.gotoSearchMatch(m.search.current)
}

func (m *Model) gotoSearchMatch(index int) {
	if len(m.search.matches) == 0 {
		return
	}
	m.search.current = (index + len(m.search.matches)) % len(m.search.matches)
	m.follow[m.selected] = false
	match := m.search.matches[m.search.current]
	m.cursorLines[m.selected] = match.line
	m.refreshViewport()

	start, end := m.searchMatchDisplayColumns(match)
	m.viewport.EnsureVisible(match.line, start, end)
	m.scrollOffsets[m.selected] = m.viewport.YOffset()
}

func (m Model) searchMatchDisplayColumns(match searchMatch) (int, int) {
	entries := m.visibleEntries()
	if match.line < 0 || match.line >= len(entries) {
		return 0, 0
	}
	runes := []rune(stripANSI(m.plainEntryLine(entries[match.line])))
	if match.start < 0 || match.end < match.start || match.end > len(runes) {
		return 0, 0
	}

	start := lipgloss.Width(string(runes[:match.start]))
	end := start + lipgloss.Width(string(runes[match.start:match.end]))
	if !newTheme(m.darkBackground).noColor {
		return start, end
	}

	for i, candidate := range m.search.matches {
		if i == m.search.current {
			break
		}
		if candidate.line == match.line {
			start += 2
			end += 2
		}
	}
	return start, end + 4
}

func (m Model) plainEntryLine(entry LogEntry) string {
	text := entry.Text
	if entry.Kind == LogEntryState {
		if entry.State == nil {
			text = "◆ STATE"
		} else {
			label := strings.ToUpper(string(entry.State.State))
			if label == "" {
				label = "UNKNOWN"
			}
			if entry.State.ExitCode != nil {
				label += fmt.Sprintf(" · exit %d", *entry.State.ExitCode)
			}
			text = "◆ STATE " + label
		}
	}
	if m.selected == tabAll {
		process := sanitizeLine(entry.Process)
		if process == "" {
			process = "system"
		}
		text = fmt.Sprintf("%s | %s", process, text)
	}
	if m.showTimestamps && !entry.Timestamp.IsZero() {
		text = entry.Timestamp.Format("15:04:05.000") + " " + text
	}
	return text
}

func (m Model) highlightCurrentLine(t theme, line string, lineIndex int) string {
	if !m.logsFocused {
		return line
	}
	idx := m.cursorLines[m.selected]
	if idx < 0 || lineIndex != idx {
		return line
	}
	if t.noColor {
		return "> " + line
	}
	line = highlightANSILine(line, t.lineHighlight)
	return padLineHighlight(line, t.lineHighlight, m.viewport.Width())
}

func padLineHighlight(line string, bg lipgloss.Style, width int) string {
	if width <= 0 {
		return line
	}
	plainWidth := ansi.StringWidth(line)
	if plainWidth >= width {
		return line
	}
	padding := strings.Repeat(" ", width-plainWidth)
	if padding == "" {
		return line
	}
	return line + buildHighlightSGR("", styleBackgroundPrefix(bg)) + padding
}

func styleBackgroundPrefix(style lipgloss.Style) string {
	return strings.TrimSuffix(style.Render(""), "\x1b[m")
}

func sgrParamParts(seq string) []string {
	if seq == "" {
		return nil
	}
	if !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m") {
		return nil
	}
	params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	if params == "" {
		return nil
	}
	return strings.Split(params, ";")
}

func foregroundSGRParts(parts []string) []string {
	if len(parts) == 0 {
		return nil
	}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "0" {
			out = out[:0]
			continue
		}
		if isBackgroundSGRPart(part) {
			continue
		}
		out = append(out, part)
	}
	return out
}

func isBackgroundSGRPart(part string) bool {
	switch {
	case part == "49":
		return true
	case strings.HasPrefix(part, "48"):
		return true
	case part >= "40" && part <= "47":
		return true
	default:
		return false
	}
}

func buildHighlightSGR(activeSGR, bgPrefix string) string {
	parts := append(foregroundSGRParts(sgrParamParts(activeSGR)), sgrParamParts(bgPrefix)...)
	if len(parts) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

func highlightANSILine(line string, bg lipgloss.Style) string {
	line = sanitizeLine(line)
	bgPrefix := styleBackgroundPrefix(bg)
	var b strings.Builder
	i := 0
	activeSGR := ""
	for i < len(line) {
		if seq, next, ok := readSGR(line, i); ok {
			activeSGR = updateActiveSGR(activeSGR, seq)
			i = next
			continue
		}
		start := i
		for i < len(line) {
			if _, _, ok := readSGR(line, i); ok {
				break
			}
			_, size := utf8.DecodeRuneInString(line[i:])
			i += size
		}
		if start >= i {
			continue
		}
		b.WriteString(buildHighlightSGR(activeSGR, bgPrefix))
		b.WriteString(line[start:i])
	}
	return b.String()
}

func (m Model) highlightSearchLine(t theme, line string, lineIndex int) string {
	if m.search.query == "" {
		return line
	}
	var matches []struct {
		start   int
		end     int
		current bool
	}
	for index, match := range m.search.matches {
		if match.line == lineIndex {
			matches = append(matches, struct {
				start   int
				end     int
				current bool
			}{match.start, match.end, index == m.search.current})
		}
	}
	if len(matches) == 0 {
		return line
	}

	plain := []rune(stripANSI(line))
	if t.noColor {
		var b strings.Builder
		position := 0
		for _, match := range matches {
			if match.start < position || match.end > len(plain) {
				continue
			}
			b.WriteString(string(plain[position:match.start]))
			value := string(plain[match.start:match.end])
			if match.current {
				b.WriteString("[[")
			} else {
				b.WriteByte('[')
			}
			b.WriteString(value)
			if match.current {
				b.WriteString("]]")
			} else {
				b.WriteByte(']')
			}
			position = match.end
		}
		b.WriteString(string(plain[position:]))
		return b.String()
	}

	return highlightANSIMatches(sanitizeLine(line), plain, matches, func(value string, current bool) string {
		style := lipgloss.NewStyle().Underline(true)
		if current {
			style = t.selected
		}
		return style.Render(value)
	})
}

func highlightANSIMatches(
	line string,
	plain []rune,
	matches []struct {
		start   int
		end     int
		current bool
	},
	styleMatch func(value string, current bool) string,
) string {
	var b strings.Builder
	plainIdx := 0
	i := 0
	activeSGR := ""
	matchPos := 0

	for i < len(line) || matchPos < len(matches) {
		if matchPos < len(matches) && plainIdx == matches[matchPos].start {
			match := matches[matchPos]
			matchPos++
			if match.start < 0 || match.end < match.start || match.end > len(plain) {
				continue
			}
			b.WriteString(styleMatch(string(plain[match.start:match.end]), match.current))
			remaining := match.end - match.start
			for remaining > 0 && i < len(line) {
				if seq, next, ok := readSGR(line, i); ok {
					activeSGR = updateActiveSGR(activeSGR, seq)
					i = next
					continue
				}
				_, size := utf8.DecodeRuneInString(line[i:])
				i += size
				remaining--
				plainIdx++
			}
			if activeSGR != "" {
				b.WriteString(activeSGR)
			}
			continue
		}
		if i >= len(line) {
			break
		}
		if seq, next, ok := readSGR(line, i); ok {
			b.WriteString(seq)
			activeSGR = updateActiveSGR(activeSGR, seq)
			i = next
			continue
		}
		_, size := utf8.DecodeRuneInString(line[i:])
		b.WriteString(line[i : i+size])
		i += size
		plainIdx++
	}
	return b.String()
}

func readSGR(s string, i int) (seq string, next int, ok bool) {
	if i >= len(s) || s[i] != 0x1b || i+1 >= len(s) || s[i+1] != '[' {
		return "", i, false
	}
	j := i + 2
	for j < len(s) {
		if s[j] >= 0x40 && s[j] <= 0x7e {
			if s[j] != 'm' {
				return "", i, false
			}
			return s[i : j+1], j + 1, true
		}
		j++
	}
	return "", i, false
}

func updateActiveSGR(active, seq string) string {
	params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	if params == "" || params == "0" {
		return ""
	}
	parts := strings.Split(params, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "0" {
			out = out[:0]
			continue
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(out, ";") + "m"
}

func newOverlayState() overlayState {
	input := textinput.New()
	input.CharLimit = 256
	input.SetWidth(48)
	return overlayState{input: input}
}

func (m *Model) openOverlay(kind overlayKind) tea.Cmd {
	return m.openOverlayMode(kind, false)
}

func (m *Model) openOverlayMode(kind overlayKind, asFilter bool) tea.Cmd {
	m.overlay.kind = kind
	m.overlay.index = 0
	m.overlay.scroll = 0
	m.overlay.previous = nil
	m.overlay.confirmation = confirmation{}
	m.overlay.searchAsFilter = false
	m.overlay.input.Reset()
	m.overlay.input.Prompt = ""
	m.overlay.input.Placeholder = ""

	switch kind {
	case overlayProcessSwitcher:
		m.overlay.input.Placeholder = "process name"
	case overlaySearch:
		m.overlay.searchQuery = m.search.query
		m.overlay.searchIndex = m.search.current
		m.overlay.searchFilter = m.search.filter
		m.overlay.searchAsFilter = asFilter
		m.search.filter = asFilter
		if asFilter {
			m.overlay.input.Placeholder = "filter current stream"
		} else {
			m.overlay.input.Placeholder = "search current stream"
		}
		m.overlay.input.SetValue(m.search.query)
		m.overlay.input.CursorEnd()
		m.refreshSearchMatches()
		m.refreshViewport()
	case overlayCommandPalette:
		m.overlay.input.Placeholder = "command"
	case overlayHelp, overlayConfirmation:
		m.overlay.input.Blur()
		return nil
	default:
		m.overlay.input.Blur()
		return nil
	}
	return m.overlay.input.Focus()
}

func (m *Model) closeOverlay() {
	m.overlay.input.Blur()
	m.overlay = newOverlayState()
}

func (m *Model) openConfirmation(command commandID, target, prompt string, restore bool) {
	var previous *overlaySnapshot
	if restore && m.overlay.kind != overlayNone {
		previous = &overlaySnapshot{
			kind:  m.overlay.kind,
			query: m.overlay.input.Value(),
			index: m.overlay.index,
		}
	}
	m.overlay.input.Blur()
	m.overlay.kind = overlayConfirmation
	m.overlay.confirmation = confirmation{command: command, target: target, prompt: prompt}
	m.overlay.previous = previous
}

func (m *Model) cancelConfirmation() tea.Cmd {
	previous := m.overlay.previous
	if previous == nil {
		m.closeOverlay()
		m.setStatus("action cancelled")
		return nil
	}
	m.overlay.kind = previous.kind
	m.overlay.index = previous.index
	m.overlay.previous = nil
	m.overlay.confirmation = confirmation{}
	m.overlay.input.SetValue(previous.query)
	m.overlay.input.CursorEnd()
	return m.overlay.input.Focus()
}

func (m Model) handleOverlayKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.overlay.kind {
	case overlayHelp:
		switch msg.String() {
		case keyEsc, keyQuestion, keyQuit:
			m.closeOverlay()
		case keyUp, keyK:
			m.scrollHelp(-1)
		case keyDown, keyJ:
			m.scrollHelp(1)
		case keyPgUp:
			m.scrollHelp(-m.overlayBodyHeight())
		case keyPgDown:
			m.scrollHelp(m.overlayBodyHeight())
		case keyHome:
			m.overlay.scroll = 0
		case keyEnd:
			m.overlay.scroll = max(0, overlayLineCount(m.helpOverlayText())-m.overlayBodyHeight())
		}
		return m, nil

	case overlayConfirmation:
		switch msg.String() {
		case "y", "Y":
			confirmed := m.overlay.confirmation
			m.closeOverlay()
			return m.executeConfirmed(confirmed)
		case keyCtrlC:
			// Double Ctrl-C: second press confirms quit only.
			if m.overlay.confirmation.command == commandQuit {
				confirmed := m.overlay.confirmation
				m.closeOverlay()
				return m.executeConfirmed(confirmed)
			}
			return m, nil
		case keyEsc, "n", "N", keyEnter:
			cmd := m.cancelConfirmation()
			return m, cmd
		default:
			return m, nil
		}

	case overlayProcessSwitcher, overlayCommandPalette:
		if msg.String() == keyEsc {
			m.closeOverlay()
			return m, nil
		}
		if msg.String() == keyEnter {
			if m.overlay.kind == overlayProcessSwitcher {
				matches := m.processMatches()
				if len(matches) == 0 {
					return m, nil
				}
				index := min(m.overlay.index, len(matches)-1)
				m.selectTab(matches[index].Name)
				m.closeOverlay()
				m.refreshViewport()
				return m, nil
			}
			commands := m.paletteMatches()
			if len(commands) == 0 {
				return m, nil
			}
			index := min(m.overlay.index, len(commands)-1)
			return m.executePaletteCommand(commands[index])
		}
		if msg.Code == tea.KeyUp {
			if m.overlay.index > 0 {
				m.overlay.index--
			}
			return m, nil
		}
		if msg.Code == tea.KeyDown {
			count := len(m.processMatches())
			if m.overlay.kind == overlayCommandPalette {
				count = len(m.paletteMatches())
			}
			if m.overlay.index < count-1 {
				m.overlay.index++
			}
			return m, nil
		}
		before := m.overlay.input.Value()
		var cmd tea.Cmd
		m.overlay.input, cmd = m.overlay.input.Update(msg)
		if m.overlay.input.Value() != before {
			m.overlay.index = 0
		}
		return m, cmd

	case overlaySearch:
		switch msg.String() {
		case keyEsc:
			m.search.query = m.overlay.searchQuery
			m.search.current = m.overlay.searchIndex
			m.search.filter = m.overlay.searchFilter
			m.closeOverlay()
			m.refreshViewport()
			return m, nil
		case keyEnter:
			m.search.query = m.overlay.input.Value()
			if m.search.query == "" {
				m.search.filter = false
			} else {
				m.search.filter = m.overlay.searchAsFilter
			}
			m.closeOverlay()
			m.refreshSearchMatches()
			if len(m.search.matches) == 0 {
				m.refreshViewport()
			} else {
				m.gotoSearchMatch(0)
			}
			return m, nil
		}
		before := m.overlay.input.Value()
		var cmd tea.Cmd
		m.overlay.input, cmd = m.overlay.input.Update(msg)
		if m.overlay.input.Value() != before {
			m.search.query = m.overlay.input.Value()
			m.refreshSearchMatches()
			m.refreshViewport()
		}
		return m, cmd
	}

	return m, nil
}

func (m *Model) processMatches() []protocol.ProcessSnapshot {
	names := make([]string, len(m.processes))
	for i, process := range m.processes {
		names[i] = process.Name
	}
	ranked := rankSubsequence(m.overlay.input.Value(), names)
	processes := make([]protocol.ProcessSnapshot, 0, len(ranked))
	for _, match := range ranked {
		processes = append(processes, m.processes[match.Index])
	}
	return processes
}

func (m *Model) paletteMatches() []paletteCommand {
	return rankCommands(m.overlay.input.Value(), m.availableCommands())
}

func (m Model) availableCommands() []paletteCommand {
	commands := make([]paletteCommand, 0, 10)
	if process, ok := m.selectedProcess(); ok {
		commands = append(commands, paletteCommand{
			id: commandRestartSelected, title: "Restart selected process", detail: process.Name,
		})
		if processCanStop(process.State) {
			commands = append(commands,
				paletteCommand{id: commandStopSelected, title: "Stop selected process", detail: process.Name},
			)
		}
		if processIsRunning(process.State) {
			commands = append(commands,
				paletteCommand{id: commandKillSelected, title: "Kill selected process", detail: process.Name},
			)
		}
		if !m.remoteTCP {
			commands = append(commands, paletteCommand{
				id: commandAttach, title: "Attach to selected process", detail: process.Name,
			})
		}
	}
	if len(m.processes) > 0 {
		commands = append(commands, paletteCommand{id: commandRestartAll, title: "Restart all"})
	}
	if m.hasRunningProcess() {
		commands = append(commands, paletteCommand{id: commandStopAll, title: "Stop all running"})
	}
	commands = append(commands,
		paletteCommand{id: commandToggleTimestamps, title: "Toggle timestamps"},
		paletteCommand{id: commandToggleWrap, title: "Toggle wrap"},
		paletteCommand{id: commandFollow, title: "Follow current stream"},
		paletteCommand{id: commandDetach, title: "Detach UI"},
		paletteCommand{id: commandQuit, title: "Quit stack"},
	)
	return commands
}

func (m Model) selectedProcess() (protocol.ProcessSnapshot, bool) {
	return m.processNamed(m.selected)
}

func (m Model) processNamed(name string) (protocol.ProcessSnapshot, bool) {
	index, ok := m.procIndex[name]
	if !ok || index < 0 || index >= len(m.processes) {
		return protocol.ProcessSnapshot{}, false
	}
	return m.processes[index], true
}

func (m Model) hasRunningProcess() bool {
	for _, process := range m.processes {
		if processCanStop(process.State) {
			return true
		}
	}
	return false
}

func processCanStop(state protocol.ProcessState) bool {
	switch state {
	case protocol.ProcessStateStarting, protocol.ProcessStateRunning, protocol.ProcessStateRestarting:
		return true
	default:
		return false
	}
}

func processIsRunning(state protocol.ProcessState) bool {
	switch state {
	case protocol.ProcessStateStarting, protocol.ProcessStateRunning,
		protocol.ProcessStateRestarting, protocol.ProcessStateStopping:
		return true
	default:
		return false
	}
}

func (m Model) executePaletteCommand(command paletteCommand) (tea.Model, tea.Cmd) {
	target := m.selected
	switch command.id {
	case commandStopSelected:
		process, ok := m.processNamed(target)
		if !ok || !processCanStop(process.State) {
			m.setStopUnavailableStatus(target, process, ok)
			return m, nil
		}
		m.openConfirmation(command.id, target, fmt.Sprintf("Stop %s? [y/N]", target), true)
		return m, nil
	case commandKillSelected:
		m.openConfirmation(command.id, target, fmt.Sprintf("Kill %s? [y/N]", target), true)
		return m, nil
	case commandStopAll:
		m.openConfirmation(command.id, "", "Stop all running processes? [y/N]", true)
		return m, nil
	case commandQuit:
		m.openConfirmation(command.id, "", "Quit Overmind and stop all processes? [y/N]", true)
		return m, nil
	case commandRestartSelected:
		m.closeOverlay()
		return m.controlSelected(controlActionRestart)
	case commandRestartAll:
		m.closeOverlay()
		m.setStatus("restart all requires stage 5 protocol support")
		return m, nil
	case commandToggleTimestamps:
		m.showTimestamps = !m.showTimestamps
		m.closeOverlay()
		m.refreshViewport()
		return m, nil
	case commandToggleWrap:
		m.toggleSoftWrap()
		m.closeOverlay()
		return m, nil
	case commandFollow:
		m.follow[m.selected] = true
		m.unread[m.selected] = 0
		m.closeOverlay()
		m.refreshViewport()
		return m, nil
	case commandAttach:
		m.closeOverlay()
		return m.attachSelected()
	case commandDetach:
		m.closeOverlay()
		return m.detach()
	}
	return m, nil
}

func (m Model) executeConfirmed(confirmed confirmation) (tea.Model, tea.Cmd) {
	switch confirmed.command {
	case commandStopSelected:
		process, ok := m.processNamed(confirmed.target)
		if !ok || !processCanStop(process.State) {
			m.setStopUnavailableStatus(confirmed.target, process, ok)
			return m, nil
		}
		return m.controlProcess("stop", confirmed.target)
	case commandKillSelected:
		m.setStatus("kill requires stage 5 protocol support")
		return m, nil
	case commandStopAll:
		m.setStatus("stop all requires stage 5 protocol support")
		return m, nil
	case commandQuit:
		m.quitting = true
		return m, m.quitStack()
	default:
		return m, nil
	}
}

func (m *Model) setStopUnavailableStatus(name string, process protocol.ProcessSnapshot, found bool) {
	if !found {
		m.setStatus(fmt.Sprintf("stop skipped: %s is no longer available", name))
		return
	}
	m.setStatus(fmt.Sprintf("stop skipped: %s is %s", name, process.State))
}

func (m Model) renderOverlay(t theme, base string, width, height int) string {
	if m.overlay.kind == overlayNone {
		return base
	}

	contentWidth := max(1, min(76, width-4))
	contentHeight := max(1, height-2)
	body := m.overlayBody(t, contentHeight)
	body = clipOverlayBody(body, contentWidth, contentHeight)
	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.border.GetForeground()).
		Padding(0, 1).
		Width(contentWidth).
		Render(body)
	dialogWidth := lipgloss.Width(dialog)
	dialogHeight := lipgloss.Height(dialog)
	x := max(0, (width-dialogWidth)/2)
	y := max(0, (height-dialogHeight)/2)

	composite := lipgloss.NewCompositor(
		lipgloss.NewLayer(base).Z(0),
		lipgloss.NewLayer(dialog).X(x).Y(y).Z(1),
	).Render()
	return fitBlock(composite, width, height)
}

func (m Model) overlayBody(t theme, maxHeight int) string {
	switch m.overlay.kind {
	case overlayHelp:
		return overlayWindow(m.helpOverlayText(), maxHeight, m.overlay.scroll)
	case overlayProcessSwitcher:
		return m.renderProcessSwitcherRows(t, max(1, min(10, maxHeight-6)))
	case overlaySearch:
		count := len(m.search.matches)
		title := "Search current stream"
		if m.overlay.searchAsFilter {
			title = "Filter current stream"
		}
		return fmt.Sprintf("%s\n\n%s\n\n%d matches · Enter accepts · Esc cancels",
			title, m.overlay.input.View(), count)
	case overlayCommandPalette:
		return m.renderCommandPalette(t)
	case overlayConfirmation:
		return "Confirm\n\n" + m.overlay.confirmation.prompt + "\n\nY confirms · Enter/Esc cancels"
	default:
		return ""
	}
}

func (m Model) renderProcessSwitcher(t theme) string {
	return m.renderProcessSwitcherRows(t, 10)
}

func (m Model) renderProcessSwitcherRows(t theme, maxRows int) string {
	var b strings.Builder
	b.WriteString("Process switcher\n\n")
	b.WriteString(m.overlay.input.View())
	b.WriteString("\n\n")
	matches := m.processMatches()
	start, end := selectionWindow(len(matches), m.overlay.index, maxRows)
	for i := start; i < end; i++ {
		process := matches[i]
		cursor := "  "
		if i == m.overlay.index {
			cursor = "> "
		}
		fmt.Fprintf(&b, "%s%s  %s  pid=%d\n", cursor, process.Name, process.State, process.PID)
	}
	if len(matches) == 0 {
		b.WriteString("  (no matches)\n")
	}
	b.WriteString("\n↑/↓ select · Enter opens · Esc cancels")
	return b.String()
}

func selectionWindow(total, selected, size int) (int, int) {
	if total <= 0 || size <= 0 {
		return 0, 0
	}
	size = min(size, total)
	selected = max(0, min(selected, total-1))
	start := selected - size/2
	start = max(0, min(start, total-size))
	return start, start + size
}

func (m Model) helpOverlayText() string {
	return "Help (↑/↓ scroll)\n" +
		strings.TrimSuffix(m.renderHelpText(), "\n") +
		"\nEsc, ? or q closes"
}

func (m Model) overlayBodyHeight() int {
	return max(1, m.height-5)
}

func (m *Model) scrollHelp(delta int) {
	maxScroll := max(0, overlayLineCount(m.helpOverlayText())-m.overlayBodyHeight())
	m.overlay.scroll = max(0, min(m.overlay.scroll+delta, maxScroll))
}

func overlayLineCount(content string) int {
	return len(strings.Split(strings.TrimSuffix(content, "\n"), "\n"))
}

func overlayWindow(content string, height, offset int) string {
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if len(lines) <= height {
		return strings.Join(lines, "\n")
	}
	offset = max(0, min(offset, len(lines)-height))
	return strings.Join(lines[offset:offset+height], "\n")
}

func clipOverlayBody(content string, width, height int) string {
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		lines[i] = truncateDisplay(line, width)
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderCommandPalette(t theme) string {
	var b strings.Builder
	b.WriteString("Command palette\n\n")
	b.WriteString(m.overlay.input.View())
	b.WriteString("\n\n")
	commands := m.paletteMatches()
	for i, command := range commands {
		if i >= 10 {
			b.WriteString("  …\n")
			break
		}
		cursor := "  "
		if i == m.overlay.index {
			cursor = "> "
		}
		fmt.Fprintf(&b, "%s%s", cursor, command.title)
		if command.detail != "" {
			fmt.Fprintf(&b, "  %s", t.subtle.Render(command.detail))
		}
		b.WriteByte('\n')
	}
	if len(commands) == 0 {
		b.WriteString("  (no matches)\n")
	}
	b.WriteString("\n↑/↓ select · Enter runs · Esc cancels")
	return b.String()
}
