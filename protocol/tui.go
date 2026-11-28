package protocol

import "time"

// WatchVersion is the version of the structured watch/control API.
const WatchVersion = 1

// Watch frame type values.
const (
	WatchFrameSnapshot = "snapshot"
	WatchFrameEvent    = "event"
	WatchFrameError    = "error"
)

// ProcessState is the authoritative lifecycle state of a process.
type ProcessState string

const (
	ProcessStateStarting   ProcessState = "starting"
	ProcessStateRunning    ProcessState = "running"
	ProcessStateStopping   ProcessState = "stopping"
	ProcessStateStopped    ProcessState = "stopped"
	ProcessStateExited     ProcessState = "exited"
	ProcessStateRestarting ProcessState = "restarting"
)

// EventType identifies the kind of watch event.
type EventType string

const (
	EventTypeLog   EventType = "log"
	EventTypeState EventType = "state"
)

// ProcessSnapshot is a point-in-time view of one process.
type ProcessSnapshot struct {
	Name        string       `json:"name"`
	PID         int          `json:"pid"`
	State       ProcessState `json:"state"`
	Color       int          `json:"color"`
	ExitCode    *int         `json:"exit_code,omitempty"`
	CanDie      bool         `json:"can_die"`
	AutoRestart bool         `json:"auto_restart"`
}

// Snapshot is the initial state sent on a watch subscription.
type Snapshot struct {
	Version   int               `json:"version"`
	Title     string            `json:"title"`
	Processes []ProcessSnapshot `json:"processes"`
	LastSeq   uint64            `json:"last_seq"`
}

// LogPayload carries a single log line.
type LogPayload struct {
	Line string `json:"line"`
}

// StatePayload carries a process lifecycle transition.
type StatePayload struct {
	State    ProcessState `json:"state"`
	PID      int          `json:"pid,omitempty"`
	ExitCode *int         `json:"exit_code,omitempty"`
}

// Event is a structured watch event.
type Event struct {
	Seq       uint64        `json:"seq"`
	Timestamp time.Time     `json:"ts"`
	Type      EventType     `json:"type"`
	Process   string        `json:"process,omitempty"`
	Log       *LogPayload   `json:"log,omitempty"`
	State     *StatePayload `json:"state,omitempty"`
}

// WatchFrame is one NDJSON frame on a watch connection.
type WatchFrame struct {
	Type     string    `json:"type"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`
	History  []Event   `json:"history,omitempty"`
	Event    *Event    `json:"event,omitempty"`
	Error    string    `json:"error,omitempty"`
}

// ControlResult is the response to a control command.
type ControlResult struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Action  string `json:"action,omitempty"`
	Process string `json:"process,omitempty"`
}
