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

func TestViewportToLogPosNoWrap(t *testing.T) {
	lines := []string{
		"abcdefghij",
		"klmnopqrst",
		"uvwxyz",
	}
	pos, ok := viewportToLogPos(lines, viewportMapInput{
		localX:       3,
		localY:       1,
		yOffset:      0,
		xOffset:      0,
		gutter:       1,
		viewWidth:    20,
		softWrap:     false,
		contentWidth: 19,
	})
	if !ok {
		t.Fatal("expected mapped position")
	}
	if pos.line != 1 || pos.col != 2 {
		t.Fatalf("pos = %+v, want line=1 col=2", pos)
	}
}

func TestViewportToLogPosSoftWrap(t *testing.T) {
	line := strings.Repeat("a", 20)
	lines := []string{line}
	// content width 10 → two visual rows; second visual row starts at col 10
	pos, ok := viewportToLogPos(lines, viewportMapInput{
		localX:       2,
		localY:       1,
		yOffset:      0,
		xOffset:      0,
		gutter:       0,
		viewWidth:    10,
		softWrap:     true,
		contentWidth: 10,
	})
	if !ok {
		t.Fatal("expected mapped position")
	}
	if pos.line != 0 || pos.col != 12 {
		t.Fatalf("pos = %+v, want line=0 col=12", pos)
	}
}
