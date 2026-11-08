package tui

import (
	"strings"
	"time"

	"github.com/redox/overmind/v2/protocol"
)

// LogEntryKind identifies the source of a displayed entry.
type LogEntryKind string

const (
	LogEntryLog   LogEntryKind = "log"
	LogEntryState LogEntryKind = "state"
)

// LogEntry is one structured line in the TUI log.
type LogEntry struct {
	retentionID uint64 // Stable identity, including entries without a protocol sequence.
	Seq         uint64
	Timestamp   time.Time
	Process     string
	Text        string
	Kind        LogEntryKind
	State       *protocol.StatePayload
}

// LogBuffer retains chronological entries within entry and byte limits.
type LogBuffer struct {
	nextID     uint64
	entries    []LogEntry
	bytes      int
	maxEntries int
	maxBytes   int
}

// NewLogBuffer creates a bounded log buffer. A non-positive limit is disabled.
func NewLogBuffer(maxEntries, maxBytes int) *LogBuffer {
	return &LogBuffer{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
	}
}

// Append adds an entry and returns entries evicted to enforce the limits.
func (b *LogBuffer) Append(entry LogEntry) []LogEntry {
	b.nextID++
	entry.retentionID = b.nextID
	b.entries = append(b.entries, entry)
	b.bytes += logEntryBytes(entry)

	var evicted []LogEntry
	for (b.maxEntries > 0 && len(b.entries) > b.maxEntries) ||
		(b.maxBytes > 0 && b.bytes > b.maxBytes) {
		oldest := b.entries[0]
		evicted = append(evicted, oldest)
		b.bytes -= logEntryBytes(oldest)
		b.entries[0] = LogEntry{}
		b.entries = b.entries[1:]
	}
	return evicted
}

// Entries returns entries matching an exact process and case-insensitive query.
// Empty process and query values disable their respective filters.
func (b *LogBuffer) Entries(process, query string) []LogEntry {
	query = strings.ToLower(query)
	entries := make([]LogEntry, 0, len(b.entries))
	for _, entry := range b.entries {
		if process != "" && entry.Process != process {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(stripANSI(entry.Text)), query) {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

// Bytes reports the retained process and text payload size.
func (b *LogBuffer) Bytes() int {
	return b.bytes
}

func logEntryBytes(entry LogEntry) int {
	return len(entry.Process) + len(entry.Text)
}
