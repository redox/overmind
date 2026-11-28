package tui

// Activity is a bounded indicator, not a count of lines the user must read.
// The All stream acknowledges every process, unless a filter hides content.
func (m Model) readingStream(process string) bool {
	return m.focused && m.follow[m.selected] && !m.selection.active() &&
		m.overlay.kind == overlayNone && !m.search.filter &&
		(m.selected == tabAll || m.selected == process)
}

func (m *Model) acknowledgeActivity() {
	if !m.readingStream(m.selected) {
		return
	}
	if m.selected == tabAll {
		clear(m.unread)
	} else {
		delete(m.unread, m.selected)
	}
}
