package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Native clipboard access avoids terminals that disable OSC52. The variable is
// replaceable in tests so running the test suite never changes the clipboard.
var writeSystemClipboard = func(text string) error {
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return errors.New("native clipboard unavailable")
	}
	_, err := macClipboardCommand("pbcopy", text)
	return err
}

var readSystemClipboard = func() (string, error) {
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return "", errors.New("native paste unavailable; use your terminal's Paste command")
	}
	return macClipboardCommand("pbpaste", "")
}

func macClipboardCommand(name, input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name)
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s: %w", name, ctx.Err())
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(output), nil
}

type clipboardResultMsg struct {
	text string
	err  error
}

func (m clipboardResultMsg) String() string { return m.text }

func copyTextCmd(text string) tea.Cmd {
	return func() tea.Msg { return clipboardResultMsg{text: text, err: writeSystemClipboard(text)} }
}

func (m Model) handleClipboardResult(msg clipboardResultMsg) (tea.Model, tea.Cmd) {
	if msg.err == nil {
		m.setStatus("copied")
		return m, nil
	}
	// OSC52 has no acknowledgement: report only that a request was sent.
	m.setStatus("terminal clipboard requested (" + msg.err.Error() + ")")
	return m, tea.SetClipboard(msg.text)
}

type clipboardPasteMsg struct {
	text string
	err  error
	kind overlayKind
}

func (m Model) pasteClipboardCmd() tea.Cmd {
	kind := m.overlay.kind
	return func() tea.Msg {
		text, err := readSystemClipboard()
		return clipboardPasteMsg{text: text, err: err, kind: kind}
	}
}

func (m Model) handleClipboardPaste(msg clipboardPasteMsg) (tea.Model, tea.Cmd) {
	if msg.kind != m.overlay.kind {
		return m, nil
	}
	if msg.err != nil {
		m.setStatus("paste: " + msg.err.Error())
		return m, nil
	}
	return m.handleInputMessage(tea.PasteMsg{Content: msg.text})
}

func (m Model) textOverlayActive() bool {
	return m.overlay.kind == overlaySearch || m.overlay.kind == overlayProcessSwitcher || m.overlay.kind == overlayCommandPalette
}

// Forward non-key messages as well: Bubbles returns private paste and cursor
// messages from commands, which must reach the focused input's Update method.
func (m Model) handleInputMessage(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.textOverlayActive() {
		return m, nil
	}
	before := m.overlay.input.Value()
	var cmd tea.Cmd
	m.overlay.input, cmd = m.overlay.input.Update(msg)
	if m.overlay.input.Value() != before {
		if m.overlay.kind == overlaySearch {
			m.search.query = m.overlay.input.Value()
			m.refreshSearchMatches()
			m.refreshViewport()
		} else {
			m.overlay.index = 0
		}
	}
	return m, cmd
}

func (m Model) copySelectionCmd() tea.Cmd {
	entries := m.visibleEntries()
	lines := make([]string, len(entries))
	for i, entry := range entries {
		lines[i] = ansi.Strip(m.plainEntryLine(entry))
	}
	return copyTextCmd(selectedText(lines, m.selection))
}
