package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/redox/overmind/v2/protocol"
)

func TestViewportViewPreservesLineHighlightAcrossANSI(t *testing.T) {
	withoutNoColor(t)
	m := stageTwoModel(120, 24)
	m.processes = []protocol.ProcessSnapshot{{Name: "app"}}
	indexProcesses(&m)
	m.selected = "app"
	m.logsFocused = true
	m.cursorLines = map[string]int{"app": 0}
	m.logs.Append(LogEntry{
		Process: "app",
		Text:    "2026-07-25 23:15:20.549756 \x1b[1;32mD\x1b[0m [51067:3760] \x1b[1;34mRails\x1b[0m -- sentry",
	})
	m.refreshViewport()
	view := m.viewport.View()
	bgPrefix := styleBackgroundPrefix(newTheme(m.darkBackground).lineHighlight)
	if strings.Count(view, bgPrefix) < 3 {
		t.Fatalf("viewport view lost backgrounds: count=%d view=%q", strings.Count(view, bgPrefix), view)
	}
	// Each colored segment should combine fg+bg in one SGR sequence.
	if strings.Contains(view, "\x1b[1;32m\x1b[48;") {
		t.Fatalf("viewport view uses split fg/bg sequences: %q", view)
	}

	full := ansi.Strip(m.View().Content)
	if !strings.Contains(full, "D") || !strings.Contains(full, "Rails") {
		t.Fatalf("full view missing log text: %q", full)
	}
}
