package start

import (
	"io"
	"sync"
	"syscall"
	"testing"

	"github.com/DarthSim/overmind/v2/protocol"
)

func newTestProcess(t *testing.T, hub *eventHub) *process {
	t.Helper()
	out, in := io.Pipe()
	o := newMultiOutput(6, false)
	o.hub = hub
	p := &process{
		output:      o,
		hub:         hub,
		stopSignal:  syscall.SIGINT,
		canDie:      false,
		canDieNow:   false,
		autoRestart: false,
		in:          in,
		out:         out,
		Name:        "web",
		Color:       2,
		Command:     "/bin/true",
		state:       protocol.ProcessStateStarting,
	}
	return p
}

func TestProcessBindSetsRunning(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)

	p.Bind("1", 4242)

	snap := p.Snapshot()
	if snap.PID != 4242 || snap.State != protocol.ProcessStateRunning {
		t.Fatalf("snapshot: %+v", snap)
	}

	history := hub.History(0)
	found := false
	for _, e := range history {
		if e.Type == protocol.EventTypeState && e.State != nil && e.State.State == protocol.ProcessStateRunning && e.State.PID == 4242 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected running state event in history: %+v", history)
	}
}

func TestProcessStopTransition(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)

	p.mu.Lock()
	p.pid = 0
	p.state = protocol.ProcessStateRunning
	p.mu.Unlock()

	p.markStopping(false)

	if p.Snapshot().State != protocol.ProcessStateStopping {
		t.Fatalf("state: %s", p.Snapshot().State)
	}
}

func TestProcessMarkExitedAndStopped(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)
	p.Bind("1", 99)

	p.markExited(3)
	if p.Snapshot().State != protocol.ProcessStateExited {
		t.Fatalf("exited state: %s", p.Snapshot().State)
	}
	if p.Snapshot().ExitCode == nil || *p.Snapshot().ExitCode != 3 {
		t.Fatalf("exit code: %+v", p.Snapshot().ExitCode)
	}

	p2 := newTestProcess(t, hub)
	p2.Bind("2", 98)
	p2.markStopped()
	if p2.Snapshot().State != protocol.ProcessStateStopped {
		t.Fatalf("stopped state: %s", p2.Snapshot().State)
	}
}

func TestProcessConcurrentSnapshot(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p.Bind("1", i+1)
			_ = p.Snapshot()
			_ = p.PID()
			_ = p.Dead()
		}(i)
	}
	wg.Wait()
}

func TestProcessRestartingTransition(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)
	p.markRestarting()
	if p.Snapshot().State != protocol.ProcessStateRestarting {
		t.Fatalf("state: %s", p.Snapshot().State)
	}
}

func TestProcessStatusHelpers(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	p := newTestProcess(t, hub)

	if p.Dead() || p.KeepingAlive() {
		t.Fatal("fresh process should not be dead/keepingAlive")
	}

	p.mu.Lock()
	p.dead = true
	p.mu.Unlock()
	if !p.Dead() {
		t.Fatal("expected dead")
	}
}
