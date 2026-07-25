package tui

import (
	"reflect"
	"testing"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

func TestLogBufferEvictsAtEntryLimit(t *testing.T) {
	buffer := NewLogBuffer(2, 1024)
	buffer.Append(LogEntry{Process: "web", Text: "one"})
	buffer.Append(LogEntry{Process: "web", Text: "two"})
	evicted := buffer.Append(LogEntry{Process: "web", Text: "three"})

	if len(evicted) != 1 || evicted[0].Text != "one" {
		t.Fatalf("evicted = %#v", evicted)
	}
	if got := entryTexts(buffer.Entries("", "")); !reflect.DeepEqual(got, []string{"two", "three"}) {
		t.Fatalf("entries = %#v", got)
	}
}

func TestLogBufferEvictsAtByteLimit(t *testing.T) {
	buffer := NewLogBuffer(10, 7)
	buffer.Append(LogEntry{Text: "1234"})
	evicted := buffer.Append(LogEntry{Text: "5678"})

	if len(evicted) != 1 || evicted[0].Text != "1234" {
		t.Fatalf("evicted = %#v", evicted)
	}
	if buffer.Bytes() != 4 {
		t.Fatalf("bytes = %d", buffer.Bytes())
	}
	if got := entryTexts(buffer.Entries("", "")); !reflect.DeepEqual(got, []string{"5678"}) {
		t.Fatalf("entries = %#v", got)
	}
}

func TestLogBufferFiltersByProcess(t *testing.T) {
	buffer := NewLogBuffer(10, 1024)
	buffer.Append(LogEntry{Process: "web", Text: "web line"})
	buffer.Append(LogEntry{Process: "worker", Text: "worker line"})
	buffer.Append(LogEntry{Process: "web", Text: "another web line"})

	got := entryTexts(buffer.Entries("web", ""))
	if !reflect.DeepEqual(got, []string{"web line", "another web line"}) {
		t.Fatalf("entries = %#v", got)
	}
}

func TestLogBufferSearchIsCaseInsensitiveAndANSIAware(t *testing.T) {
	buffer := NewLogBuffer(10, 1024)
	const styledText = "Request FA\x1b[31mIL\x1b[0mED"
	buffer.Append(LogEntry{Process: "web", Text: styledText})
	buffer.Append(LogEntry{Process: "worker", Text: "request complete"})

	got := buffer.Entries("", "failed")
	if len(got) != 1 || got[0].Process != "web" {
		t.Fatalf("entries = %#v", got)
	}
	if got[0].Text != styledText {
		t.Fatalf("rendered text changed: %q", got[0].Text)
	}
}

func TestLogBufferPreservesStructuredEntryFields(t *testing.T) {
	timestamp := time.Date(2026, 7, 25, 12, 34, 56, 0, time.UTC)
	buffer := NewLogBuffer(10, 1024)
	buffer.Append(LogEntry{
		Seq:       42,
		Timestamp: timestamp,
		Process:   "web",
		Text:      "ready",
		Kind:      LogEntryState,
		State: &protocol.StatePayload{
			State:    protocol.ProcessStateExited,
			PID:      123,
			ExitCode: intPointer(2),
		},
	})

	got := buffer.Entries("", "")
	if len(got) != 1 {
		t.Fatalf("entries = %#v", got)
	}
	if got[0].Seq != 42 || !got[0].Timestamp.Equal(timestamp) || got[0].Process != "web" ||
		got[0].Text != "ready" || got[0].Kind != LogEntryState {
		t.Fatalf("entry = %#v", got[0])
	}
	if got[0].State == nil || got[0].State.State != protocol.ProcessStateExited ||
		got[0].State.PID != 123 || got[0].State.ExitCode == nil || *got[0].State.ExitCode != 2 {
		t.Fatalf("state = %#v", got[0].State)
	}
}

func entryTexts(entries []LogEntry) []string {
	texts := make([]string, len(entries))
	for i, entry := range entries {
		texts[i] = entry.Text
	}
	return texts
}

func intPointer(value int) *int {
	return &value
}
