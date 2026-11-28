package protocol

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEventJSONRoundTrip(t *testing.T) {
	exitCode := 1
	original := Event{
		Seq:       42,
		Timestamp: time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC),
		Type:      EventTypeState,
		Process:   "web",
		State: &StatePayload{
			State:    ProcessStateExited,
			PID:      1234,
			ExitCode: &exitCode,
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded Event
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Seq != original.Seq {
		t.Errorf("seq: got %d want %d", decoded.Seq, original.Seq)
	}
	if decoded.Type != EventTypeState {
		t.Errorf("type: got %q want %q", decoded.Type, EventTypeState)
	}
	if decoded.Process != "web" {
		t.Errorf("process: got %q want web", decoded.Process)
	}
	if decoded.State == nil || decoded.State.State != ProcessStateExited {
		t.Errorf("state payload: %+v", decoded.State)
	}
	if decoded.State.ExitCode == nil || *decoded.State.ExitCode != 1 {
		t.Errorf("exit code: %+v", decoded.State.ExitCode)
	}
}

func TestWatchFrameSnapshotJSONRoundTrip(t *testing.T) {
	original := WatchFrame{
		Type: "snapshot",
		Snapshot: &Snapshot{
			Version: WatchVersion,
			Title:   "myapp",
			LastSeq: 7,
			Processes: []ProcessSnapshot{
				{Name: "web", PID: 10, State: ProcessStateRunning, Color: 2},
			},
		},
		History: []Event{
			{
				Seq:       7,
				Timestamp: time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC),
				Type:      EventTypeLog,
				Process:   "web",
				Log:       &LogPayload{Line: "hello"},
			},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded WatchFrame
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Type != "snapshot" {
		t.Errorf("type: got %q", decoded.Type)
	}
	if decoded.Snapshot == nil || decoded.Snapshot.Title != "myapp" {
		t.Errorf("snapshot: %+v", decoded.Snapshot)
	}
	if len(decoded.History) != 1 || decoded.History[0].Log.Line != "hello" {
		t.Errorf("history: %+v", decoded.History)
	}
}

func TestControlResultJSONRoundTrip(t *testing.T) {
	original := ControlResult{OK: false, Error: "unknown process", Action: "restart", Process: "nope"}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded ControlResult
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.OK || decoded.Error != "unknown process" || decoded.Action != "restart" {
		t.Errorf("decoded: %+v", decoded)
	}
}
