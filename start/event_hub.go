package start

import (
	"sync"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

const (
	systemStream = "system"

	defaultMaxEvents = 2000
	defaultMaxBytes  = 2 * 1024 * 1024
)

type eventHub struct {
	mu sync.Mutex

	maxEvents int
	maxBytes  int

	seq     uint64
	streams map[string]*eventStream
	subs    map[chan protocol.Event]struct{}
}

type eventStream struct {
	events []protocol.Event
	bytes  int
}

func newEventHub(maxEvents, maxBytes int) *eventHub {
	if maxEvents <= 0 {
		maxEvents = defaultMaxEvents
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}

	return &eventHub{
		maxEvents: maxEvents,
		maxBytes:  maxBytes,
		streams:   make(map[string]*eventStream),
		subs:      make(map[chan protocol.Event]struct{}),
	}
}

func (h *eventHub) PublishLog(process, line string) protocol.Event {
	return h.publish(protocol.Event{
		Type:    protocol.EventTypeLog,
		Process: process,
		Log:     &protocol.LogPayload{Line: line},
	})
}

func (h *eventHub) PublishState(process string, state protocol.ProcessState, pid int, exitCode *int) protocol.Event {
	return h.publish(protocol.Event{
		Type:    protocol.EventTypeState,
		Process: process,
		State: &protocol.StatePayload{
			State:    state,
			PID:      pid,
			ExitCode: exitCode,
		},
	})
}

func (h *eventHub) publish(e protocol.Event) protocol.Event {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.seq++
	e.Seq = h.seq
	e.Timestamp = time.Now().UTC()

	streamName := e.Process
	if streamName == "" {
		streamName = systemStream
	}

	stream := h.streams[streamName]
	if stream == nil {
		stream = &eventStream{}
		h.streams[streamName] = stream
	}

	size := eventSize(e)
	stream.events = append(stream.events, e)
	stream.bytes += size
	h.evict(stream)

	for ch := range h.subs {
		select {
		case ch <- e:
		default:
			// Slow subscribers drop live events; they can reconnect with lastSeq.
		}
	}

	return e
}

func (h *eventHub) evict(stream *eventStream) {
	for len(stream.events) > 1 && (len(stream.events) > h.maxEvents || stream.bytes > h.maxBytes) {
		oldest := stream.events[0]
		stream.bytes -= eventSize(oldest)
		if stream.bytes < 0 {
			stream.bytes = 0
		}
		stream.events = stream.events[1:]
	}
}

// Subscribe returns a live channel, history of events with Seq > afterSeq,
// and the high-water sequence at subscription time.
// History is merged across streams and ordered by sequence.
func (h *eventHub) Subscribe(afterSeq uint64) (chan protocol.Event, []protocol.Event, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	history := h.historyLocked(afterSeq)
	ch := make(chan protocol.Event, 256)
	h.subs[ch] = struct{}{}
	return ch, history, h.seq
}

func (h *eventHub) Unsubscribe(ch chan protocol.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

func (h *eventHub) LastSeq() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

func (h *eventHub) History(afterSeq uint64) []protocol.Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.historyLocked(afterSeq)
}

func (h *eventHub) historyLocked(afterSeq uint64) []protocol.Event {
	var total int
	for _, stream := range h.streams {
		total += len(stream.events)
	}

	merged := make([]protocol.Event, 0, total)
	for _, stream := range h.streams {
		for _, e := range stream.events {
			if e.Seq > afterSeq {
				merged = append(merged, e)
			}
		}
	}

	// Insertion sort is fine for bounded buffers; keep deps minimal.
	for i := 1; i < len(merged); i++ {
		j := i
		for j > 0 && merged[j-1].Seq > merged[j].Seq {
			merged[j-1], merged[j] = merged[j], merged[j-1]
			j--
		}
	}

	return merged
}

func eventSize(e protocol.Event) int {
	n := 64 // fixed fields overhead
	n += len(e.Process)
	if e.Log != nil {
		n += len(e.Log.Line)
	}
	if e.State != nil {
		n += len(e.State.State) + 16
	}
	return n
}
