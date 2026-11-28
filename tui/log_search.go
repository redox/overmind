package tui

import "unicode"

type searchCache struct {
	buffer     *LogBuffer
	stream     string
	query      string
	timestamps bool
	lines      []searchedLine
}

type searchedLine struct {
	id       uint64
	matchEnd int
}

func (m *Model) refreshSearchMatches() []LogEntry {
	entries := m.logs.Entries(m.selected, "")
	if m.search.query == "" {
		m.search.matches = nil
		m.search.current = 0
		m.search.cache = searchCache{}
		return entries
	}

	query := []rune(m.search.query)
	for i, r := range query {
		query[i] = unicode.ToLower(r)
	}

	old := m.search.cache
	cache := searchCache{buffer: m.logs, stream: m.selected, query: m.search.query, timestamps: m.showTimestamps}
	oldMatches := m.search.matches
	if old.buffer != cache.buffer || old.stream != cache.stream || old.query != cache.query || old.timestamps != cache.timestamps {
		old.lines = nil
		oldMatches = nil
	}

	cache.lines = make([]searchedLine, len(entries))
	matches := make([]searchMatch, 0, len(oldMatches))
	visible := entries[:0]
	oldIndex := 0
	oldStart := 0
	// Retention IDs are ordered. Keep spans for surviving entries and find
	// matches only in new text. Filtered-out lines also stay in the cache.
	for i, entry := range entries {
		for oldIndex < len(old.lines) && old.lines[oldIndex].id < entry.retentionID {
			oldStart = old.lines[oldIndex].matchEnd
			oldIndex++
		}
		before := len(matches)
		if oldIndex < len(old.lines) && old.lines[oldIndex].id == entry.retentionID {
			for _, match := range oldMatches[oldStart:old.lines[oldIndex].matchEnd] {
				match.line = len(visible)
				matches = append(matches, match)
			}
		} else {
			text := []rune(stripANSI(m.plainEntryLine(entry)))
			matches = appendSearchMatches(matches, len(visible), text, query)
		}
		cache.lines[i] = searchedLine{id: entry.retentionID, matchEnd: len(matches)}
		if !m.search.filter || len(matches) > before {
			visible = append(visible, entry)
		}
	}
	clear(entries[len(visible):])
	m.search.cache = cache
	m.search.matches = matches
	m.search.current = min(m.search.current, max(0, len(matches)-1))
	return visible
}

func appendSearchMatches(matches []searchMatch, line int, text, query []rune) []searchMatch {
	for start := 0; start+len(query) <= len(text); {
		matched := true
		for offset, want := range query {
			if unicode.ToLower(text[start+offset]) != want {
				matched = false
				break
			}
		}
		if !matched {
			start++
			continue
		}
		matches = append(matches, searchMatch{line: line, start: start, end: start + len(query)})
		start += len(query)
	}
	return matches
}
