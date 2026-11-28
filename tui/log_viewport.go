package tui

import (
	"slices"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type logLine struct {
	text  string
	cells int
}

type logViewport struct {
	width, height    int
	xOffset, yOffset int
	contentWidth     int
	maxLineWidth     int
	lines            []logLine
	rowStarts        []int // Starts of wrapped lines, followed by the total row count.
}

func (v logViewport) Width() int   { return v.width }
func (v logViewport) Height() int  { return v.height }
func (v logViewport) XOffset() int { return v.xOffset }
func (v logViewport) YOffset() int { return v.yOffset }
func (v logViewport) AtBottom() bool {
	return v.yOffset >= v.maxYOffset()
}

func (v *logViewport) SetWidth(width int)    { v.width = width }
func (v *logViewport) SetHeight(height int)  { v.height = height }
func (v *logViewport) GotoBottom()           { v.SetYOffset(v.maxYOffset()) }
func (v *logViewport) ScrollUp(rows int)     { v.SetYOffset(v.yOffset - rows) }
func (v *logViewport) ScrollDown(rows int)   { v.SetYOffset(v.yOffset + rows) }
func (v *logViewport) ScrollLeft(cells int)  { v.SetXOffset(v.xOffset - cells) }
func (v *logViewport) ScrollRight(cells int) { v.SetXOffset(v.xOffset + cells) }
func (v *logViewport) SetYOffset(row int)    { v.yOffset = max(0, min(row, v.maxYOffset())) }
func (v *logViewport) SetXOffset(cell int) {
	v.xOffset = max(0, min(cell, v.maxLineWidth-v.contentWidth))
}

func (v *logViewport) setLines(lines []logLine, width int, wrap bool) {
	v.lines = lines
	v.contentWidth = width
	v.maxLineWidth = 0
	if wrap {
		v.xOffset = 0
		v.rowStarts = slices.Grow(v.rowStarts[:0], len(lines)+1)
		v.rowStarts = append(v.rowStarts, 0)
		rows := 0
		for _, line := range lines {
			rows += max(1, (line.cells+width-1)/width)
			v.rowStarts = append(v.rowStarts, rows)
		}
	} else {
		v.rowStarts = nil
		for _, line := range lines {
			v.maxLineWidth = max(v.maxLineWidth, line.cells)
		}
		v.SetXOffset(v.xOffset)
	}
}

func (v logViewport) maxYOffset() int {
	return max(0, v.lineStart(len(v.lines))-v.height)
}

func (v logViewport) lineStart(index int) int {
	if v.rowStarts == nil {
		return index
	}
	return v.rowStarts[index]
}

func (v logViewport) lineAt(row int) int {
	if v.rowStarts == nil {
		return min(row, len(v.lines))
	}
	return sort.Search(len(v.lines), func(i int) bool { return v.rowStarts[i+1] > row })
}

func (m Model) renderLogViewport(t theme) string {
	v := m.viewport
	width := v.contentWidth
	rows := make([]string, 0, v.height)
	line := v.lineAt(v.yOffset)
	for line < len(v.lines) && len(rows) < v.height {
		content := m.highlightSelectionLine(t, v.lines[line].text, line)
		content = m.highlightCurrentLine(t, content, line)
		content = m.highlightSearchLine(t, content, line)
		gutter := m.logGutter(t, line)
		lineStart := v.lineStart(line)
		start := max(v.yOffset, lineStart)
		end := min(v.lineStart(line+1), start+v.height-len(rows))
		cells := v.lines[line].cells
		ascii := len(content) == cells && content == v.lines[line].text
		cell := v.xOffset + (start-lineStart)*width
		if !ascii && end-start > 1 && cells > (end-start)*width {
			// Avoid rescanning the hidden portion of a long wrapped line for
			// every row. Keep the original offsets if the cut crosses a grapheme.
			right := cell + (end-start)*width
			clipped := ansi.Cut(content, cell, right)
			if clippedWidth := ansi.StringWidth(clipped); clippedWidth == min(right, cells)-cell {
				content, cells, cell = clipped, clippedWidth, 0
			}
		}
		for row := start; row < end; row++ {
			text := content
			if cell != 0 || cells > width {
				if ascii {
					// Printable ASCII has one byte per cell and no styling to carry.
					text = content[min(cell, len(content)):min(cell+width, len(content))]
				} else {
					text = ansi.Cut(content, cell, cell+width)
				}
			}
			rows = append(rows, gutter+text)
			cell += width
		}
		line++
	}
	return lipgloss.NewStyle().Width(v.width).Height(v.height).Render(strings.Join(rows, "\n"))
}
