package tui

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

func TestWideViewRendersProcessSidebar(t *testing.T) {
	withoutNoColor(t)
	m := stageTwoModel(120, 24)
	m.selected = "web"
	m.unread["worker"] = 3
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 2},
		{Name: "worker", State: protocol.ProcessStateExited, ExitCode: intPointer(7), Color: 3},
	}
	indexProcesses(&m)

	content := ansi.Strip(m.View().Content)
	for _, want := range []string{"PROCESSES", "All", "web", "PID 101", "worker", "EXIT 7", "3 unread"} {
		if !strings.Contains(content, want) {
			t.Fatalf("wide view missing %q:\n%s", want, content)
		}
	}
}

func TestNavigationHintsMatchPaneFocus(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	for _, tc := range []struct {
		name        string
		logsFocused bool
		wantHelp    string
		wantFooter  string
	}{
		{
			name:        "process mode",
			logsFocused: false,
			wantHelp:    "↑↓ / j k          move process focus (Enter focuses logs)",
			wantFooter:  "j/k/↑↓ move process focus · Enter logs",
		},
		{
			name:        "logs mode",
			logsFocused: true,
			wantHelp:    "↑↓ / j k          move log line (Esc returns to processes)",
			wantFooter:  "j/k/↑↓ move line · ←→/h l pan · v/V select · Esc processes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := stageTwoModel(120, 24)
			m.logsFocused = tc.logsFocused

			help := m.renderHelpText()
			if !strings.Contains(help, tc.wantHelp) {
				t.Fatalf("help missing %q:\n%s", tc.wantHelp, help)
			}

			footer := ansi.Strip(m.renderContextFooter(newTheme(m.darkBackground)))
			if !strings.Contains(footer, tc.wantFooter) {
				t.Fatalf("footer missing %q:\n%s", tc.wantFooter, footer)
			}
		})
	}
}

func TestCompactViewUsesTabsBelowSidebarBreakpoint(t *testing.T) {
	withoutNoColor(t)
	m := stageTwoModel(95, 20)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 2},
		{Name: "worker", PID: 102, State: protocol.ProcessStateStarting, Color: 3},
	}
	indexProcesses(&m)

	content := ansi.Strip(m.View().Content)
	if strings.Contains(content, "PROCESSES") {
		t.Fatalf("compact view unexpectedly rendered sidebar:\n%s", content)
	}
	for _, want := range []string{"[All]", "web", "worker"} {
		if !strings.Contains(content, want) {
			t.Fatalf("compact view missing %q:\n%s", want, content)
		}
	}
}

func TestNoColorViewContainsNoANSI(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(120, 20)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 196},
	}
	indexProcesses(&m)
	m.logs.Append(LogEntry{Process: "web", Text: "\x1b[31mred\x1b[0m"})
	m.refreshViewport()

	content := m.View().Content
	if strings.Contains(content, "\x1b") {
		t.Fatalf("NO_COLOR output contains ANSI: %q", content)
	}
	if !strings.Contains(content, "red") {
		t.Fatalf("NO_COLOR output lost log text:\n%s", content)
	}
}

func TestUnicodeProcessNamesRespectDisplayWidth(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(96, 18)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "界面-🚀-worker", PID: 101, State: protocol.ProcessStateRunning, Color: 2},
	}
	indexProcesses(&m)

	content := m.View().Content
	if !strings.Contains(content, "界面-🚀-worker") {
		t.Fatalf("unicode process name missing:\n%s", content)
	}
	for _, line := range strings.Split(content, "\n") {
		if width := ansi.StringWidth(line); width > m.width {
			t.Fatalf("line width = %d, want <= %d: %q", width, m.width, line)
		}
	}
}

func TestMinimumTerminalRendersCompleteFrame(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(minWidth, minHeight)
	m.logs.Append(LogEntry{Process: "web", Text: strings.Repeat("界", 50)})
	m.refreshViewport()

	content := m.View().Content
	if strings.Contains(content, "too small") {
		t.Fatalf("minimum terminal rejected:\n%s", content)
	}
	lines := strings.Split(content, "\n")
	if len(lines) > minHeight {
		t.Fatalf("view height = %d, want <= %d:\n%s", len(lines), minHeight, content)
	}
	for _, line := range lines {
		if width := ansi.StringWidth(line); width > minWidth {
			t.Fatalf("line width = %d, want <= %d: %q", width, minWidth, line)
		}
	}
}

func TestHistoricalStateEventsDoNotOverrideSnapshotState(t *testing.T) {
	m := stageTwoModel(80, 20)
	m.applyFrame(protocol.WatchFrame{
		Type: protocol.WatchFrameSnapshot,
		Snapshot: &protocol.Snapshot{
			Processes: []protocol.ProcessSnapshot{
				{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 2},
			},
			LastSeq: 2,
		},
		History: []protocol.Event{{
			Seq:     1,
			Type:    protocol.EventTypeState,
			Process: "web",
			State: &protocol.StatePayload{
				State:    protocol.ProcessStateExited,
				PID:      101,
				ExitCode: intPointer(7),
			},
		}},
	})

	process := m.processes[0]
	if process.State != protocol.ProcessStateRunning || process.PID != 101 || process.ExitCode != nil {
		t.Fatalf("process snapshot = %#v", process)
	}
	if idx, ok := m.procIndex["web"]; !ok || idx != 0 {
		t.Fatalf("process index = %d, present = %t", idx, ok)
	}
}

func TestLiveStateEventUpdatesProcessSnapshotAndSidebar(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(120, 20)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 2},
	}
	indexProcesses(&m)

	m.applyFrame(protocol.WatchFrame{
		Type: protocol.WatchFrameEvent,
		Event: &protocol.Event{
			Seq:     1,
			Type:    protocol.EventTypeState,
			Process: "web",
			State: &protocol.StatePayload{
				State:    protocol.ProcessStateExited,
				PID:      202,
				ExitCode: intPointer(7),
			},
		},
	})

	process := m.processes[0]
	if process.State != protocol.ProcessStateExited || process.PID != 202 ||
		process.ExitCode == nil || *process.ExitCode != 7 {
		t.Fatalf("process snapshot = %#v", process)
	}
	content := m.View().Content
	if !strings.Contains(content, "web") || !strings.Contains(content, "EXIT 7") ||
		strings.Contains(content, "RUNNING") {
		t.Fatalf("sidebar did not reflect live state:\n%s", content)
	}
}

func TestStateEventsRenderAsLogMarkers(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(80, 20)
	m.ingestEvent(protocol.Event{
		Seq:     1,
		Type:    protocol.EventTypeState,
		Process: "web",
		State: &protocol.StatePayload{
			State:    protocol.ProcessStateExited,
			ExitCode: intPointer(7),
		},
	}, false)
	m.refreshViewport()

	content := m.View().Content
	for _, want := range []string{"STATE", "EXITED", "exit 7"} {
		if !strings.Contains(content, want) {
			t.Fatalf("state marker missing %q:\n%s", want, content)
		}
	}
}

func TestFullRowBackgroundSurvivesStyledSegments(t *testing.T) {
	withoutNoColor(t)
	m := stageTwoModel(120, 20)
	m.selected = "web"
	m.processes = []protocol.ProcessSnapshot{
		{Name: "web", PID: 101, State: protocol.ProcessStateRunning, Color: 196},
	}
	indexProcesses(&m)

	tm := newTheme(m.darkBackground)
	viewLines := strings.Split(m.View().Content, "\n")
	assertBackgroundCoversLine(t, "top bar", viewLines[0])
	assertBackgroundCoversLine(t, "status bar", viewLines[len(viewLines)-2])

	processLines := strings.Split(m.renderProcessList(tm, processListWidth, 5), "\n")
	assertBackgroundCoversLine(t, "selected process", processLines[2])
}

func TestProcessListOverflowIncludesReplacedProcess(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := stageTwoModel(120, 20)
	m.processes = []protocol.ProcessSnapshot{
		{Name: "one"},
		{Name: "two"},
		{Name: "three"},
		{Name: "four"},
	}
	indexProcesses(&m)

	list := m.renderProcessList(newTheme(m.darkBackground), processListWidth, 5)
	if !strings.Contains(list, "2 more") {
		t.Fatalf("overflow label should count replaced and later processes:\n%s", list)
	}
}

func stageTwoModel(width, height int) Model {
	m := testModel()
	m.width = width
	m.height = height
	m.resizeViewport()
	return m
}

func indexProcesses(m *Model) {
	for i, process := range m.processes {
		m.procIndex[process.Name] = i
		m.follow[process.Name] = true
	}
}

func withoutNoColor(t *testing.T) {
	t.Helper()
	value, ok := os.LookupEnv("NO_COLOR")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ok {
			_ = os.Setenv("NO_COLOR", value)
		} else {
			_ = os.Unsetenv("NO_COLOR")
		}
	})
}

func assertBackgroundCoversLine(t *testing.T, name, line string) {
	t.Helper()
	background := false
	for i := 0; i < len(line); {
		if strings.HasPrefix(line[i:], "\x1b[") {
			end := strings.IndexByte(line[i+2:], 'm')
			if end < 0 {
				t.Fatalf("%s contains unterminated SGR: %q", name, line[i:])
			}
			params := strings.Split(line[i+2:i+2+end], ";")
			for _, param := range params {
				value := 0
				if param != "" {
					var err error
					value, err = strconv.Atoi(param)
					if err != nil {
						t.Fatalf("%s contains invalid SGR parameter %q", name, param)
					}
				}
				switch {
				case value == 0 || value == 49:
					background = false
				case value == 48, value >= 40 && value <= 47, value >= 100 && value <= 107:
					background = true
				}
			}
			i += end + 3
			continue
		}

		_, size := utf8.DecodeRuneInString(line[i:])
		if size == 0 {
			break
		}
		grapheme := line[i : i+size]
		if ansi.StringWidth(grapheme) > 0 && !background {
			t.Fatalf("%s background ended before column %d: %q", name, ansi.StringWidth(line[:i]), line)
		}
		i += size
	}
}
