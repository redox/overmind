package tui

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/DarthSim/overmind/v2/protocol"
)

type theme struct {
	noColor bool

	topBar          lipgloss.Style
	title           lipgloss.Style
	subtle          lipgloss.Style
	statusBar       lipgloss.Style
	footer          lipgloss.Style
	connected       lipgloss.Style
	connecting      lipgloss.Style
	disconnected    lipgloss.Style
	selected        lipgloss.Style
	selectedBlurred lipgloss.Style
	unread          lipgloss.Style
	paused          lipgloss.Style
	border          lipgloss.Style
	stateRunning    lipgloss.Style
	statePending    lipgloss.Style
	stateStopped    lipgloss.Style
	stateFailed     lipgloss.Style
	stateMarker     lipgloss.Style
}

func newTheme(darkBackground bool) theme {
	_, noColor := os.LookupEnv("NO_COLOR")
	if noColor {
		return theme{noColor: true}
	}

	adaptive := lipgloss.LightDark(darkBackground)
	accent := adaptive(lipgloss.Color("#005F87"), lipgloss.Color("#7DD3FC"))
	accentSoft := adaptive(lipgloss.Color("#D7EAF2"), lipgloss.Color("#173B4D"))
	text := adaptive(lipgloss.Color("#20242A"), lipgloss.Color("#E6EDF3"))
	muted := adaptive(lipgloss.Color("#687078"), lipgloss.Color("#84919D"))
	surface := adaptive(lipgloss.Color("#E8EDF1"), lipgloss.Color("#202830"))
	success := adaptive(lipgloss.Color("#18794E"), lipgloss.Color("#56D364"))
	warning := adaptive(lipgloss.Color("#9A6700"), lipgloss.Color("#E3B341"))
	danger := adaptive(lipgloss.Color("#CF222E"), lipgloss.Color("#FF7B72"))

	return theme{
		topBar:          lipgloss.NewStyle().Bold(true).Foreground(text).Background(surface),
		title:           lipgloss.NewStyle().Bold(true).Foreground(accent),
		subtle:          lipgloss.NewStyle().Foreground(muted),
		statusBar:       lipgloss.NewStyle().Foreground(text).Background(surface),
		footer:          lipgloss.NewStyle().Foreground(muted),
		connected:       lipgloss.NewStyle().Bold(true).Foreground(success),
		connecting:      lipgloss.NewStyle().Bold(true).Foreground(warning),
		disconnected:    lipgloss.NewStyle().Bold(true).Foreground(danger),
		selected:        lipgloss.NewStyle().Bold(true).Foreground(accent).Background(accentSoft),
		selectedBlurred: lipgloss.NewStyle().Bold(true).Foreground(accent),
		unread:          lipgloss.NewStyle().Bold(true).Foreground(warning),
		paused:          lipgloss.NewStyle().Bold(true).Foreground(warning),
		border:          lipgloss.NewStyle().Foreground(accent),
		stateRunning:    lipgloss.NewStyle().Bold(true).Foreground(success),
		statePending:    lipgloss.NewStyle().Bold(true).Foreground(warning),
		stateStopped:    lipgloss.NewStyle().Bold(true).Foreground(muted),
		stateFailed:     lipgloss.NewStyle().Bold(true).Foreground(danger),
		stateMarker:     lipgloss.NewStyle().Bold(true).Foreground(accent),
	}
}

func (t theme) processName(name string, color int) string {
	return t.processStyle(color).Render(name)
}

func (t theme) processStyle(color int) lipgloss.Style {
	if t.noColor || color < 0 || color > 255 {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(color))
}

func (t theme) lifecycleBadge(process protocol.ProcessSnapshot) string {
	label, style := t.lifecycleBadgeParts(process)
	return style.Render(label)
}

func (t theme) lifecycleBadgeParts(process protocol.ProcessSnapshot) (string, lipgloss.Style) {
	label := strings.ToUpper(string(process.State))
	if label == "" {
		label = "UNKNOWN"
	}
	if process.State == protocol.ProcessStateExited && process.ExitCode != nil {
		label = fmt.Sprintf("EXIT %d", *process.ExitCode)
	}

	if t.noColor {
		return "[" + label + "]", lipgloss.NewStyle()
	}

	style := t.stateStopped
	switch process.State {
	case protocol.ProcessStateRunning:
		style = t.stateRunning
	case protocol.ProcessStateStarting, protocol.ProcessStateRestarting, protocol.ProcessStateStopping:
		style = t.statePending
	case protocol.ProcessStateExited:
		if process.ExitCode != nil && *process.ExitCode != 0 {
			style = t.stateFailed
		}
	}
	return label, style
}

func (t theme) stateEventMarker(state *protocol.StatePayload) string {
	if state == nil {
		return "STATE"
	}

	label := strings.ToUpper(string(state.State))
	if label == "" {
		label = "UNKNOWN"
	}
	if state.ExitCode != nil {
		label += fmt.Sprintf(" · exit %d", *state.ExitCode)
	}
	marker := "◆ STATE " + label
	if t.noColor {
		return marker
	}

	style := t.stateMarker
	switch state.State {
	case protocol.ProcessStateRunning:
		style = t.stateRunning
	case protocol.ProcessStateStarting, protocol.ProcessStateRestarting, protocol.ProcessStateStopping:
		style = t.statePending
	case protocol.ProcessStateExited:
		if state.ExitCode != nil && *state.ExitCode != 0 {
			style = t.stateFailed
		} else {
			style = t.stateStopped
		}
	case protocol.ProcessStateStopped:
		style = t.stateStopped
	}
	return style.Render(marker)
}

func (t theme) connectionLabel(connected, connecting bool) string {
	label, style := t.connectionParts(connected, connecting)
	return style.Render(label)
}

func (t theme) connectionParts(connected, connecting bool) (string, lipgloss.Style) {
	switch {
	case connecting:
		if t.noColor {
			return "CONNECTING", lipgloss.NewStyle()
		}
		return "CONNECTING", t.connecting
	case connected:
		if t.noColor {
			return "CONNECTED", lipgloss.NewStyle()
		}
		return "CONNECTED", t.connected
	default:
		if t.noColor {
			return "DISCONNECTED", lipgloss.NewStyle()
		}
		return "DISCONNECTED", t.disconnected
	}
}

func (t theme) borderGlyph(focused bool) string {
	if t.noColor {
		if focused {
			return "|"
		}
		return ":"
	}
	glyph := "│"
	if focused {
		return t.border.Render(glyph)
	}
	return t.subtle.Render(glyph)
}
