package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/DarthSim/overmind/v2/protocol"
)

const (
	wideLayoutBreakpoint = 96
	processListWidth     = 36
)

func (m Model) renderProcessList(t theme, width, height int) string {
	if width < 1 || height < 1 {
		return ""
	}

	lines := make([]string, 0, height)
	lines = append(lines, t.title.Render(" PROCESSES"))
	lines = append(lines, m.renderProcessRow(t, tabAll, "All", protocol.ProcessSnapshot{}, width))
	for _, process := range m.processes {
		if len(lines) >= height {
			break
		}
		lines = append(lines, m.renderProcessRow(t, process.Name, process.Name, process, width))
	}
	if len(m.processes)+2 > height && height > 0 {
		hidden := len(m.processes) - max(0, height-3)
		lines[height-1] = t.subtle.Render(fmt.Sprintf(" … %d more", hidden))
	}

	for len(lines) < height {
		lines = append(lines, "")
	}
	for i := range lines {
		lines[i] = padDisplay(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderProcessRow(t theme, id, name string, process protocol.ProcessSnapshot, width int) string {
	prefix := "  "
	if id == m.selected {
		if m.processPaneActive() {
			prefix = "> "
		} else {
			prefix = ": "
		}
	}

	var cues []styledSegment
	if id == tabAll {
		if unread := m.totalUnread(); unread > 0 {
			cues = append(cues, styledSegment{
				text:  fmt.Sprintf("%d unread", unread),
				style: t.unread,
			})
		}
	} else {
		label, style := t.lifecycleBadgeParts(process)
		cues = append(cues, styledSegment{text: label, style: style})
		switch {
		case process.State == protocol.ProcessStateExited && process.ExitCode != nil:
			// The lifecycle badge already carries the exit code.
		case process.PID > 0:
			cues = append(cues, styledSegment{
				text:  fmt.Sprintf("PID %d", process.PID),
				style: t.subtle,
			})
		}
		if unread := m.unread[id]; unread > 0 {
			cues = append(cues, styledSegment{
				text:  fmt.Sprintf("%d unread", unread),
				style: t.unread,
			})
		}
	}

	nameWidth := width - ansi.StringWidth(prefix)
	if len(cues) > 0 {
		nameWidth -= styledSegmentsWidth(cues) + len(cues)
	}
	if nameWidth < 1 {
		nameWidth = 1
	}
	name = truncateDisplay(name, nameWidth)

	segments := []styledSegment{{text: prefix}}
	nameSegment := styledSegment{text: name}
	if id != tabAll {
		nameSegment.style = t.processStyle(process.Color)
	}
	segments = append(segments, nameSegment)
	for _, cue := range cues {
		segments = append(segments, styledSegment{text: " "}, cue)
	}

	base := lipgloss.NewStyle()
	if id == m.selected && !t.noColor {
		if m.processPaneActive() {
			base = t.selected
		} else {
			base = t.selectedBlurred
		}
	}
	return renderStyledRow(base, segments, width)
}

func (m Model) totalUnread() int {
	total := 0
	for _, unread := range m.unread {
		total += unread
	}
	return total
}
