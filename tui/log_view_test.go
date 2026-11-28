package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

func TestLogRefreshReusesRetainedFormatting(t *testing.T) {
	for _, tc := range []struct {
		name   string
		search searchState
	}{
		{name: "all logs"},
		{name: "filtered", search: searchState{query: "request", filter: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel()
			m.processes = []protocol.ProcessSnapshot{{Name: "web", Color: 3}}
			m.procIndex["web"] = 0
			m.search = tc.search
			line := strings.Repeat("request ", 12)
			for range defaultLogMaxEntries {
				m.logs.Append(LogEntry{Process: "web", Text: line})
			}
			m.refreshViewport()

			allocs := testing.AllocsPerRun(3, func() {
				m.logs.Append(LogEntry{Process: "web", Text: "new " + line})
				m.refreshViewport()
			})
			if allocs > 200 {
				t.Fatalf("refresh with one new line allocated %.0f times", allocs)
			}
			if got := m.workspaceContent(); !strings.Contains(got, "new request") {
				t.Fatalf("new line is missing from viewport: %q", got)
			}
		})
	}
}

func BenchmarkWrappedLogRefresh(b *testing.B) {
	m := testModel()
	m.toggleSoftWrap()
	text := strings.Repeat("long request log with Unicode 界 ", 8)
	for range defaultLogMaxEntries {
		m.logs.Append(LogEntry{Process: "web", Text: text})
	}
	m.refreshViewport()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.logs.Append(LogEntry{Process: "web", Text: text})
		m.refreshViewport()
		_ = m.View()
	}
}

func TestWrappedSearchKeepsGraphemeOnOneRow(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	m := testModel()
	m.selectTab("web")
	m.viewport.SetWidth(6)
	m.viewport.SetHeight(2)
	m.toggleSoftWrap()
	m.logs.Append(LogEntry{Process: "web", Text: "ab👩‍💻x"})
	m.search.query = "💻"
	m.refreshViewport()

	rows := strings.Split(ansi.Strip(m.workspaceContent()), "\n")
	if len(rows) != 2 || rows[0] != " ab👩‍💻x" {
		t.Fatalf("wrapped search changed visible rows: %q", rows)
	}
}

func TestWrappedLongANSILogShowsTail(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := testModel()
	m.selectTab("web")
	m.viewport.SetWidth(15)
	m.viewport.SetHeight(3)
	m.toggleSoftWrap()
	m.logs.Append(LogEntry{Process: "web", Text: "\x1b[31m" + strings.Repeat("x", 13*32) + "tail\x1b[0m"})
	m.refreshViewport()

	rows := strings.Split(ansi.Strip(m.workspaceContent()), "\n")
	if len(rows) != 3 || strings.TrimSpace(rows[2]) != "tail" {
		t.Fatalf("wrapped tail is missing: %q", rows)
	}
	if pos, ok := m.mapLogsLocal(2, 2); !ok || pos != (logPos{line: 0, col: 13 * 32}) {
		t.Fatalf("wrapped tail maps to %+v, ok = %v", pos, ok)
	}
}

// Render just the log pane with the same theme as the full TUI.
func (m Model) workspaceContent() string {
	return m.renderLogViewport(newTheme(m.darkBackground))
}
