package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestBracketedPasteUpdatesEveryTextOverlay(t *testing.T) {
	for _, kind := range []overlayKind{overlaySearch, overlayProcessSwitcher, overlayCommandPalette} {
		t.Run(string(rune('0'+kind)), func(t *testing.T) {
			m := selectionTestModel()
			m.openOverlay(kind)
			m.overlay.index = 3
			updated, _ := m.Update(tea.PasteMsg{Content: "alpha"})
			m = updated.(Model)
			if m.overlay.input.Value() != "alpha" {
				t.Fatalf("pasted input = %q", m.overlay.input.Value())
			}
			if kind == overlaySearch && m.search.query != "alpha" {
				t.Fatalf("search = %q", m.search.query)
			}
			if kind != overlaySearch && m.overlay.index != 0 {
				t.Fatal("paste must reset results cursor")
			}
		})
	}
}

func TestCopyDoesNotReportSuccessBeforeCommandRuns(t *testing.T) {
	m := selectionTestModel()
	m.selection = logSelection{kind: selectionVisualLine}
	updated, _ := m.yankSelection()
	if updated.(Model).status == "copied" {
		t.Fatal("copy reported success without attempting clipboard write")
	}
}

func TestCopyClipboardReportsNativeErrorsAndFallsBack(t *testing.T) {
	old := writeSystemClipboard
	t.Cleanup(func() { writeSystemClipboard = old })
	writeSystemClipboard = func(string) error { return errors.New("pbcopy unavailable") }
	result := copyTextCmd("alpha")().(clipboardResultMsg)
	m := selectionTestModel()
	updated, cmd := m.handleClipboardResult(result)
	if !strings.Contains(updated.(Model).status, "terminal") {
		t.Fatalf("status = %q", updated.(Model).status)
	}
	if cmd == nil || strings.Contains(updated.(Model).status, "copied") {
		t.Fatal("must request OSC52 without claiming confirmed copy")
	}
}

func TestCopyClipboardReportsNativeSuccess(t *testing.T) {
	old := writeSystemClipboard
	t.Cleanup(func() { writeSystemClipboard = old })
	var got string
	writeSystemClipboard = func(s string) error { got = s; return nil }
	result := copyTextCmd("alpha")().(clipboardResultMsg)
	updated, cmd := selectionTestModel().handleClipboardResult(result)
	if got != "alpha" || updated.(Model).status != "copied" || cmd != nil {
		t.Fatal("native copy did not complete")
	}
}

func TestSuperVPastesIntoSearch(t *testing.T) {
	old := readSystemClipboard
	t.Cleanup(func() { readSystemClipboard = old })
	readSystemClipboard = func() (string, error) { return "beta", nil }
	m := selectionTestModel()
	m.openOverlay(overlaySearch)
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: 'v', Mod: tea.ModSuper}))
	if cmd == nil {
		t.Fatal("super+v did not request paste")
	}
	updated, _ = updated.(Model).Update(cmd())
	m = updated.(Model)
	if m.overlay.input.Value() != "beta" || m.search.query != "beta" {
		t.Fatalf("paste did not update search: %q", m.overlay.input.Value())
	}
}

func TestMouseDragCopiesAndRetainsSelection(t *testing.T) {
	stubClipboardWrite(t)
	var copied string
	writeSystemClipboard = func(text string) error { copied = text; return nil }
	m := selectionTestModel()
	m.refreshViewport()
	m.beginMouseSelection(1, 0)
	m.updateMouseSelection(5, 1)
	updated, cmd := m.handleMouseRelease(tea.MouseReleaseMsg(tea.Mouse{X: processListWidth + 1 + 5, Y: 2, Button: tea.MouseLeft}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("completed drag did not copy")
	}
	result := cmd()
	if copied != "alpha\nbeta" {
		t.Fatalf("copied = %q", copied)
	}
	if !m.selection.active() || m.selection.dragging {
		t.Fatal("completed drag highlight must remain")
	}
	updated, _ = m.Update(result)
	if !updated.(Model).selection.active() {
		t.Fatal("clipboard completion cleared highlight")
	}
}

func TestMouseClickDoesNotCopy(t *testing.T) {
	stubClipboardWrite(t)
	writeSystemClipboard = func(string) error { t.Fatal("single click wrote clipboard"); return nil }
	m := selectionTestModel()
	m.refreshViewport()
	m.beginMouseSelection(1, 0)
	updated, cmd := m.handleMouseRelease(tea.MouseReleaseMsg(tea.Mouse{X: processListWidth + 2, Y: 1, Button: tea.MouseLeft}))
	if cmd != nil {
		t.Fatal("single click returned clipboard command")
	}
	if updated.(Model).selection.active() {
		t.Fatal("single click left selection")
	}
}
