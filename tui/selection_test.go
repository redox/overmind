package tui

import (
	"strings"
	"testing"
)

func TestNormalizeSelectionRange(t *testing.T) {
	sel := logSelection{
		kind:   selectionVisual,
		anchor: logPos{line: 3, col: 5},
		cursor: logPos{line: 1, col: 2},
	}
	start, end := sel.normalized()
	if start != (logPos{line: 1, col: 2}) || end != (logPos{line: 3, col: 5}) {
		t.Fatalf("normalized = %+v %+v", start, end)
	}
}

func TestSelectedTextCharacterWise(t *testing.T) {
	lines := []string{
		"hello world",
		"second line",
		"third",
	}
	sel := logSelection{
		kind:   selectionVisual,
		anchor: logPos{line: 0, col: 6},
		cursor: logPos{line: 1, col: 5},
	}
	got := selectedText(lines, sel)
	want := "world\nsecond"
	if got != want {
		t.Fatalf("selectedText = %q, want %q", got, want)
	}
}

func TestSelectedTextLineWise(t *testing.T) {
	lines := []string{"one", "two", "three"}
	sel := logSelection{
		kind:   selectionVisualLine,
		anchor: logPos{line: 2, col: 0},
		cursor: logPos{line: 0, col: 9},
	}
	got := selectedText(lines, sel)
	want := "one\ntwo\nthree"
	if got != want {
		t.Fatalf("selectedText = %q, want %q", got, want)
	}
}

func TestSelectedTextSingleLinePartial(t *testing.T) {
	lines := []string{"abcdef"}
	sel := logSelection{
		kind:   selectionMouse,
		anchor: logPos{line: 0, col: 1},
		cursor: logPos{line: 0, col: 3},
	}
	got := selectedText(lines, sel)
	if got != "bcd" {
		t.Fatalf("selectedText = %q, want %q", got, "bcd")
	}
}

func TestSelectionActive(t *testing.T) {
	var sel logSelection
	if sel.active() {
		t.Fatal("zero selection should be inactive")
	}
	sel.kind = selectionVisual
	if !sel.active() {
		t.Fatal("visual selection should be active")
	}
}

func TestHighlightSelectionSpan(t *testing.T) {
	style := func(s string) string { return "[" + s + "]" }
	got := highlightSelectionSpan("abcdef", 2, 4, style)
	if got != "ab[cde]f" {
		t.Fatalf("highlight = %q, want %q", got, "ab[cde]f")
	}
}

func TestScreenToLogsLocalWide(t *testing.T) {
	// top bar at y=0; workspace starts at y=1; sidebar 36 + border 1
	x, y, ok := screenToLogsLocal(120, 24, processListWidth+1+3, 5)
	if !ok {
		t.Fatal("expected hit in logs region")
	}
	if x != 3 || y != 4 {
		t.Fatalf("logs-local = (%d,%d), want (3,4)", x, y)
	}
	_, _, ok = screenToLogsLocal(120, 24, 2, 5)
	if ok {
		t.Fatal("sidebar click should miss logs region")
	}
}

func TestScreenToLogsLocalCompact(t *testing.T) {
	// top bar y=0, tabs y=1, logs start y=2
	x, y, ok := screenToLogsLocal(80, 24, 4, 5)
	if !ok {
		t.Fatal("expected hit in logs region")
	}
	if x != 4 || y != 3 {
		t.Fatalf("logs-local = (%d,%d), want (4,3)", x, y)
	}
	_, _, ok = screenToLogsLocal(80, 24, 4, 1)
	if ok {
		t.Fatal("tab row should miss logs region")
	}
}

func TestMapLogsLocal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		lines         []string
		x, y          int
		width, offset int
		wrap          bool
		want          logPos
	}{
		{name: "unwrapped", lines: []string{"abcdefghij", "klmnopqrst", "uvwxyz"}, x: 4, y: 1, width: 20, want: logPos{line: 1, col: 2}},
		{name: "wrapped", lines: []string{strings.Repeat("a", 20)}, x: 4, y: 1, width: 12, wrap: true, want: logPos{line: 0, col: 12}},
		{name: "wrapped grapheme", lines: []string{"e\u0301界👩‍💻x", "tail"}, x: 2, width: 5, offset: 1, wrap: true, want: logPos{line: 0, col: 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel()
			m.selectTab("web")
			m.viewport.SetWidth(tc.width)
			m.viewport.SetHeight(2)
			m.softWrap = tc.wrap
			for _, text := range tc.lines {
				m.logs.Append(LogEntry{Process: "web", Text: text})
			}
			m.refreshViewport()
			m.viewport.SetYOffset(tc.offset)
			if got, ok := m.mapLogsLocal(tc.x, tc.y); !ok || got != tc.want {
				t.Fatalf("position = %+v, ok = %v, want %+v", got, ok, tc.want)
			}
		})
	}
}

func TestSelectionPreservesGraphemeClusters(t *testing.T) {
	for _, text := range []string{"e\u0301x", "👩‍💻x"} {
		want := strings.TrimSuffix(text, "x")
		sel := logSelection{kind: selectionMouse, anchor: logPos{}, cursor: logPos{}}
		if got := selectedText([]string{text}, sel); got != want {
			t.Errorf("selectedText(%q) = %q, want %q", text, got, want)
		}
		if got := highlightSelectionSpan(text, 0, 0, func(s string) string { return "[" + s + "]" }); got != "["+want+"]x" {
			t.Errorf("highlight = %q", got)
		}
	}
}

func TestDisplayColumnMapsGraphemeStart(t *testing.T) {
	for _, tc := range []struct {
		text       string
		cell, want int
	}{
		{"e\u0301x", 1, 2}, {"👩‍💻x", 1, 0}, {"👩‍💻x", 2, 3},
	} {
		if got := displayColToRuneIndex([]rune(tc.text), tc.cell); got != tc.want {
			t.Errorf("%q cell %d = %d, want %d", tc.text, tc.cell, got, tc.want)
		}
	}
}

func TestScreenToLogsLocalRejectsBeyondRightEdge(t *testing.T) {
	if _, _, ok := screenToLogsLocal(120, 24, 120, 5); ok {
		t.Fatal("outside terminal accepted")
	}
}
