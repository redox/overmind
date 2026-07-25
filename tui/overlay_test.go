package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

func TestModalCapturesKeysAndEscapeClosesIt(t *testing.T) {
	m := stageFourModel()
	m.openOverlay(overlayProcessSwitcher)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "q"}))
	m = updated.(Model)
	if m.overlay.kind != overlayProcessSwitcher || m.overlay.input.Value() != "q" {
		t.Fatalf("overlay = %v, query = %q", m.overlay.kind, m.overlay.input.Value())
	}
	if m.quitting {
		t.Fatal("process switcher leaked q to workspace")
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)
	if m.overlay.kind != overlayNone {
		t.Fatalf("overlay = %v, want none", m.overlay.kind)
	}
	if m.overlay.input.Focused() {
		t.Fatal("closed modal retained text input focus")
	}
}

func TestGlobalOverlayKeysChooseOneFocusOwner(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tea.Key
		want overlayKind
	}{
		{name: "help", key: tea.Key{Text: "?"}, want: overlayHelp},
		{name: "processes", key: tea.Key{Text: "p"}, want: overlayProcessSwitcher},
		{name: "search", key: tea.Key{Text: "/"}, want: overlaySearch},
		{name: "filter", key: tea.Key{Text: "%"}, want: overlaySearch},
		{name: "commands", key: tea.Key{Code: 'p', Mod: tea.ModCtrl}, want: overlayCommandPalette},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := stageFourModel()
			updated, _ := m.Update(tea.KeyPressMsg(tc.key))
			m = updated.(Model)
			if m.overlay.kind != tc.want {
				t.Fatalf("overlay = %v, want %v", m.overlay.kind, tc.want)
			}
		})
	}
}

func TestConfirmationEscapeRestoresPaletteFocus(t *testing.T) {
	m := stageFourModel()
	m.selected = "web"
	m.openOverlay(overlayCommandPalette)
	m.overlay.input.SetValue("stop")

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if m.overlay.kind != overlayConfirmation {
		t.Fatalf("overlay = %v, want confirmation", m.overlay.kind)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)
	if m.overlay.kind != overlayCommandPalette {
		t.Fatalf("overlay = %v, want palette", m.overlay.kind)
	}
	if !m.overlay.input.Focused() || m.overlay.input.Value() != "stop" {
		t.Fatalf("restored focus=%t query=%q", m.overlay.input.Focused(), m.overlay.input.Value())
	}
}

func TestProcessSwitcherHandlesEmptyMatches(t *testing.T) {
	m := stageFourModel()
	m.openOverlay(overlayProcessSwitcher)
	m.overlay.input.SetValue("missing")

	if got := m.processMatches(); len(got) != 0 {
		t.Fatalf("matches = %v", got)
	}
	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if m.overlay.kind != overlayProcessSwitcher {
		t.Fatalf("empty accept closed overlay: %v", m.overlay.kind)
	}
}

func TestTextInputEditsUnicodeByRune(t *testing.T) {
	m := stageFourModel()
	m.openOverlay(overlayProcessSwitcher)

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "界🚀"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyBackspace}))
	m = updated.(Model)
	if got := m.overlay.input.Value(); got != "界" {
		t.Fatalf("query after backspace = %q, want 界", got)
	}
}

func TestSearchHighlightsAndNavigatesCurrentStream(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "first Alpha"})
	m.logs.Append(LogEntry{Process: "worker", Text: "alpha elsewhere"})
	m.logs.Append(LogEntry{Process: "web", Text: "second alpha"})
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "/"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "alpha"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)

	if m.search.query != "alpha" || len(m.search.matches) != 2 || m.search.current != 0 {
		t.Fatalf("search = %#v", m.search)
	}
	if got := m.viewport.View(); !strings.Contains(got, "[Alpha]") || !strings.Contains(got, "[alpha]") {
		t.Fatalf("highlighted viewport = %q", got)
	}

	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "n"}))
	m = updated.(Model)
	if m.search.current != 1 {
		t.Fatalf("next current = %d", m.search.current)
	}
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "N"}))
	m = updated.(Model)
	if m.search.current != 0 {
		t.Fatalf("previous current = %d", m.search.current)
	}
}

func TestSearchNavigationRevealsWideUnicodeMatch(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(40, 12)
	m.selected = "web"
	m.logs.Append(LogEntry{
		Process: "web",
		Text:    "hit " + strings.Repeat("界", 30) + " hit",
	})
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "/"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "hit"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "n"}))
	m = updated.(Model)

	if m.viewport.XOffset() == 0 {
		t.Fatal("next match did not scroll horizontally")
	}
	if got := m.viewport.View(); !strings.Contains(got, "[[hit]]") {
		t.Fatalf("current match is not visible after navigation: %q", got)
	}
}

func TestSearchUsesNonOverlappingNavigableMatches(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "aaa"})
	m.search.query = "aa"
	m.refreshViewport()

	if got := len(m.search.matches); got != 1 {
		t.Fatalf("matches = %d, want 1 non-overlapping match", got)
	}
	if got := m.viewport.View(); !strings.Contains(got, "[[aa]]a") {
		t.Fatalf("current match is not rendered distinctly: %q", got)
	}
}

func TestHighlightSearchLinePreservesANSIOutsideMatch(t *testing.T) {
	m := Model{}
	m.search.query = "alpha"
	m.search.matches = []searchMatch{{line: 0, start: 7, end: 12}}
	m.search.current = 0

	line := "\x1b[32mprefix\x1b[0m alpha \x1b[34msuffix\x1b[0m"
	got := m.highlightSearchLine(theme{
		selected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7DD3FC")),
	}, line, 0)

	if !strings.Contains(got, "\x1b[32m") {
		t.Fatalf("lost prefix color: %q", got)
	}
	if !strings.Contains(got, "\x1b[34m") {
		t.Fatalf("lost suffix color: %q", got)
	}
	if stripANSI(got) != "prefix alpha suffix" {
		t.Fatalf("plain text changed: %q", stripANSI(got))
	}
}

const semanticLoggerLine = "2026-07-24 18:02:38.855937 \x1b[32mD\x1b[0m [97776:4480] \x1b[32mRails\x1b[0m -- sentry -- [Sentry::MetricEventBuffer] Initialized buffer with max_items=1000, flush_interval=5s"

func TestHighlightCurrentLineCoversSemanticLoggerLine(t *testing.T) {
	m := Model{logsFocused: true, cursorLines: map[string]int{"app": 0}, selected: "app", width: 120, height: 24}
	m.viewport = viewport.New(viewport.WithWidth(96), viewport.WithHeight(21))
	got := m.highlightCurrentLine(theme{
		lineHighlight: lipgloss.NewStyle().Background(lipgloss.Color("#173B4D")),
	}, semanticLoggerLine, 0)

	if strings.TrimRight(stripANSI(got), " ") != stripANSI(semanticLoggerLine) {
		t.Fatalf("plain text changed: got %q want %q", strings.TrimRight(stripANSI(got), " "), stripANSI(semanticLoggerLine))
	}
	if !strings.Contains(got, "48;") {
		t.Fatalf("missing highlight background: %q", got)
	}
	if strings.Contains(got, "\x1b[32m") || strings.Contains(got, "\x1b[0m") {
		t.Fatalf("line-local ANSI should not leak after highlight: %q", got)
	}
	dIdx := strings.Index(stripANSI(got), "D")
	rIdx := strings.Index(stripANSI(got), "Rails")
	if dIdx <= 0 || rIdx <= 0 {
		t.Fatalf("missing expected log text: %q", stripANSI(got))
	}
	if !strings.Contains(got[:rIdx], "48;") {
		t.Fatalf("highlight missing before Rails: %q", got)
	}
}

func TestSemanticLoggerLineHighlightInView(t *testing.T) {
	withoutNoColor(t)
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "app"}}
	indexProcesses(&m)
	m.selected = "app"
	m.logsFocused = true
	m.cursorLines = map[string]int{"app": 0}
	m.logs.Append(LogEntry{Process: "app", Text: semanticLoggerLine})
	m.refreshViewport()

	view := m.viewport.View()
	if !strings.Contains(view, "48;") {
		t.Fatalf("viewport missing highlight background: %q", view)
	}

	full := m.View().Content
	if !strings.Contains(full, "48;") {
		t.Fatalf("full view missing highlight background: %q", full)
	}

	contentWidth := 120 - processListWidth - 1
	rerendered := lipgloss.NewStyle().Width(contentWidth).Height(21).Render(view)
	dPos := strings.Index(stripANSI(rerendered), "D")
	if dPos < 0 {
		t.Fatal("missing D")
	}
	window := rerendered[max(0, dPos-40):min(len(rerendered), dPos+40)]
	if !strings.Contains(window, ";2;") {
		t.Fatalf("lipgloss width render dropped highlight near D: %q", window)
	}

	fitted := fitBlock(rerendered, contentWidth, 21)
	dPos = strings.Index(stripANSI(fitted), "D")
	window = fitted[max(0, dPos-40):min(len(fitted), dPos+40)]
	if !strings.Contains(window, ";2;") {
		t.Fatalf("fitBlock dropped highlight near D: %q", window)
	}
}

func TestFilterHidesNonMatchingLinesAndHighlights(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "keep alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "drop beta"})
	m.logs.Append(LogEntry{Process: "web", Text: "keep ALPHA too"})
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "%"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "alpha"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)

	if !m.search.filter || m.search.query != "alpha" {
		t.Fatalf("search = %#v", m.search)
	}
	view := m.viewport.View()
	if strings.Contains(view, "beta") {
		t.Fatalf("filter kept non-matching line: %q", view)
	}
	if !strings.Contains(view, "[alpha]") && !strings.Contains(view, "[Alpha]") && !strings.Contains(view, "[ALPHA]") {
		t.Fatalf("filter did not highlight matches: %q", view)
	}
	if !strings.Contains(view, "keep") {
		t.Fatalf("filter dropped matching lines: %q", view)
	}
}

func TestSearchAcceptClearsActiveFilter(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "keep alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "drop beta"})
	m.search.query = "alpha"
	m.search.filter = true
	m.refreshViewport()
	if strings.Contains(m.viewport.View(), "beta") {
		t.Fatal("precondition: filter should hide beta")
	}

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "/"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)

	if m.search.filter {
		t.Fatal("accepting search left filter enabled")
	}
	if !strings.Contains(m.viewport.View(), "beta") {
		t.Fatalf("search accept did not restore non-matching lines: %q", m.viewport.View())
	}
}

func TestEmptyAcceptClearsQueryAndFilter(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "keep alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "drop beta"})
	m.search.query = "alpha"
	m.search.filter = true
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "%"}))
	m = updated.(Model)
	m.overlay.input.SetValue("")
	m.search.query = ""
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)

	if m.search.query != "" || m.search.filter {
		t.Fatalf("empty accept left search = %#v", m.search)
	}
	if !strings.Contains(m.viewport.View(), "beta") {
		t.Fatalf("empty accept did not restore all lines: %q", m.viewport.View())
	}
}

func TestFilterEscapeRestoresPreviousState(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.selected = "web"
	m.logs.Append(LogEntry{Process: "web", Text: "keep alpha"})
	m.logs.Append(LogEntry{Process: "web", Text: "drop beta"})
	m.search.query = "alpha"
	m.search.filter = true
	m.refreshViewport()

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "%"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: "x"}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	m = updated.(Model)

	if m.search.query != "alpha" || !m.search.filter {
		t.Fatalf("escape restored search = %#v", m.search)
	}
	if strings.Contains(m.viewport.View(), "beta") {
		t.Fatalf("escape did not restore filtered view: %q", m.viewport.View())
	}
}

func TestConfirmationDefaultsToCancel(t *testing.T) {
	backend := &fakeBackend{
		controlResult: protocol.ControlResult{OK: true, Action: "stop", Process: "web"},
	}
	m := stageFourModel()
	m.backend = backend
	m.selected = "web"

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "s"}))
	m = updated.(Model)
	if m.overlay.kind != overlayConfirmation {
		t.Fatalf("overlay = %v, want confirmation", m.overlay.kind)
	}

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if cmd != nil || backend.controlAction != "" {
		t.Fatalf("default confirmation executed action %q", backend.controlAction)
	}
	if m.overlay.kind != overlayNone {
		t.Fatalf("overlay = %v, want none", m.overlay.kind)
	}
}

func TestStopConfirmationExecutesOnYes(t *testing.T) {
	backend := &fakeBackend{
		controlResult: protocol.ControlResult{OK: true, Action: "stop", Process: "web"},
	}
	m := stageFourModel()
	m.backend = backend
	m.selected = "web"

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "s"}))
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y"}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("confirmed stop returned no command")
	}
	_ = cmd()
	if backend.controlAction != "stop" || backend.controlName != "web" {
		t.Fatalf("control = %q %q", backend.controlAction, backend.controlName)
	}
}

func TestStopAvailabilityMatchesDirectKeyAndPalette(t *testing.T) {
	for _, tc := range []struct {
		state protocol.ProcessState
		want  bool
	}{
		{state: protocol.ProcessStateStarting, want: true},
		{state: protocol.ProcessStateRunning, want: true},
		{state: protocol.ProcessStateRestarting, want: true},
		{state: protocol.ProcessStateStopping, want: false},
		{state: protocol.ProcessStateStopped, want: false},
		{state: protocol.ProcessStateExited, want: false},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			m := stageFourModel()
			m.selected = "web"
			m.processes[m.procIndex["web"]].State = tc.state

			if got := hasCommand(m.availableCommands(), commandStopSelected); got != tc.want {
				t.Fatalf("palette stop availability = %t, want %t", got, tc.want)
			}

			updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "s"}))
			m = updated.(Model)
			if cmd != nil {
				t.Fatal("direct stop unexpectedly returned an immediate command")
			}
			if got := m.overlay.kind == overlayConfirmation; got != tc.want {
				t.Fatalf("direct stop confirmation = %t, want %t (status %q)", got, tc.want, m.status)
			}
		})
	}
}

func TestStaleStopConfirmationDoesNotRepeatStop(t *testing.T) {
	backend := &fakeBackend{
		controlResult: protocol.ControlResult{OK: true, Action: "stop", Process: "web"},
	}
	m := stageFourModel()
	m.backend = backend
	m.selected = "web"

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Text: "s"}))
	m = updated.(Model)
	m.processes[m.procIndex["web"]].State = protocol.ProcessStateStopping

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y"}))
	m = updated.(Model)
	if cmd != nil {
		_ = cmd()
	}
	if backend.controlAction != "" {
		t.Fatalf("stale confirmation executed %q for %q", backend.controlAction, backend.controlName)
	}
	if !strings.Contains(m.status, "stopping") {
		t.Fatalf("status = %q, want current-state feedback", m.status)
	}
}

func TestRestartIsImmediateWhileDestructiveActionsConfirm(t *testing.T) {
	backend := &fakeBackend{
		controlResult: protocol.ControlResult{OK: true, Action: controlActionRestart, Process: "web"},
	}
	m := stageFourModel()
	m.backend = backend
	m.selected = "web"

	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "r"}))
	m = updated.(Model)
	if m.overlay.kind != overlayNone || cmd == nil {
		t.Fatalf("restart overlay=%v cmd=%v", m.overlay.kind, cmd)
	}
	_ = cmd()
	if backend.controlAction != controlActionRestart {
		t.Fatalf("restart action = %q", backend.controlAction)
	}

	for _, tc := range []struct {
		key  string
		want commandID
	}{
		{key: "s", want: commandStopSelected},
		{key: "x", want: commandKillSelected},
		{key: "q", want: commandQuit},
	} {
		m.closeOverlay()
		updated, _ = m.Update(tea.KeyPressMsg(tea.Key{Text: tc.key}))
		m = updated.(Model)
		if m.overlay.kind != overlayConfirmation || m.overlay.confirmation.command != tc.want {
			t.Fatalf("%q confirmation = %#v", tc.key, m.overlay.confirmation)
		}
	}
}

func TestPaletteDefinesAllStageFourCommands(t *testing.T) {
	m := stageFourModel()
	m.selected = "web"
	commands := m.availableCommands()

	for _, id := range []commandID{
		commandRestartSelected,
		commandStopSelected,
		commandKillSelected,
		commandRestartAll,
		commandStopAll,
		commandToggleTimestamps,
		commandToggleWrap,
		commandFollow,
		commandAttach,
		commandDetach,
		commandQuit,
	} {
		if !hasCommand(commands, id) {
			t.Fatalf("palette missing %q: %v", id, commands)
		}
	}
}

func TestContextInvalidCommandsAreSuppressed(t *testing.T) {
	m := stageFourModel()
	m.selected = tabAll
	m.remoteTCP = true

	commands := m.availableCommands()
	for _, command := range commands {
		switch command.id {
		case commandRestartSelected, commandStopSelected, commandKillSelected, commandAttach:
			t.Fatalf("invalid command %q was available", command.id)
		}
	}
	if !hasCommand(commands, commandToggleTimestamps) || !hasCommand(commands, commandQuit) {
		t.Fatalf("global commands missing: %v", commands)
	}

	m.selected = "web"
	commands = m.availableCommands()
	if hasCommand(commands, commandAttach) {
		t.Fatal("remote TCP palette exposed attach")
	}
}

func TestHelpListsEveryStageFourBinding(t *testing.T) {
	m := stageFourModel()
	help := m.renderHelpText()
	for _, want := range []string{"/", "%", "n / N", "Ctrl-P", "p", "x", "r", "s", "Enter", "a", "w", "d", "q"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help missing %q:\n%s", want, help)
		}
	}
}

func TestHelpOverlayFits80x24(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(80, 24)
	m.openOverlay(overlayHelp)

	help := m.helpOverlayText()
	for _, want := range []string{
		"Help",
		"global: restart all, stop all, timestamps, wrap, follow, detach, quit",
		"Esc, ? or q closes",
	} {
		if !strings.Contains(help, want) {
			t.Fatalf("help overlay missing %q:\n%s", want, help)
		}
	}
	content := m.View().Content
	if !strings.Contains(content, "Help") {
		t.Fatalf("view missing help chrome:\n%s", content)
	}
	lines := strings.Split(content, "\n")
	if len(lines) > 24 {
		t.Fatalf("view height = %d, want <= 24", len(lines))
	}
	for _, line := range lines {
		if width := ansi.StringWidth(line); width > 80 {
			t.Fatalf("line width = %d, want <= 80: %q", width, line)
		}
	}
}

func TestProcessSwitcherScrollsSelectionIntoView(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageFourModel()
	m.processes = nil
	m.procIndex = map[string]int{}
	for i := range 12 {
		name := fmt.Sprintf("proc-%02d", i)
		m.procIndex[name] = i
		m.processes = append(m.processes, protocol.ProcessSnapshot{
			Name:  name,
			State: protocol.ProcessStateRunning,
		})
	}
	m.openOverlay(overlayProcessSwitcher)

	for range 11 {
		updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
		m = updated.(Model)
	}
	body := m.renderProcessSwitcher(newTheme(m.darkBackground))
	if !strings.Contains(body, "> proc-11") {
		t.Fatalf("selected process is outside rendered window:\n%s", body)
	}
	if strings.Contains(body, "proc-00") {
		t.Fatalf("switcher did not scroll away from first process:\n%s", body)
	}

	updated, _ := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if m.selected != "proc-11" {
		t.Fatalf("Enter selected %q, want proc-11", m.selected)
	}
}

func stageFourModel() Model {
	m := stageTwoModel(100, 20)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning},
		{Name: "worker", PID: 102, State: protocol.ProcessStateStopped},
	}
	indexProcesses(&m)
	return m
}

func hasCommand(commands []paletteCommand, id commandID) bool {
	for _, command := range commands {
		if command.id == id {
			return true
		}
	}
	return false
}
