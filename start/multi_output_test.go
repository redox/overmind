package start

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/DarthSim/overmind/v2/protocol"
)

func TestMultiOutputPublishesLogEvents(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	o := newMultiOutput(6, false)
	o.hub = hub

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() {
		os.Stdout = old
		w.Close()
		r.Close()
	}()

	proc := &process{Name: "web", Color: 2}
	o.WriteLine(proc, []byte("hello world"))
	o.WriteBoldLinef(nil, "system msg")

	// Drain stdout asynchronously so WriteLine doesn't block forever on pipe buffer
	done := make(chan struct{})
	go func() {
		io.Copy(io.Discard, r)
		close(done)
	}()

	o.Stop()
	w.Close()
	<-done

	history := hub.History(0)
	if len(history) < 2 {
		t.Fatalf("expected log events, got %+v", history)
	}

	var foundProc, foundSystem bool
	for _, e := range history {
		if e.Type != protocol.EventTypeLog || e.Log == nil {
			continue
		}
		if e.Process == "web" && e.Log.Line == "hello world" {
			foundProc = true
		}
		if e.Process == systemStream && e.Log.Line == "\033[1msystem msg\033[0m" {
			foundSystem = true
		}
	}
	if !foundProc {
		t.Fatalf("missing process log: %+v", history)
	}
	if !foundSystem {
		t.Fatalf("missing system log: %+v", history)
	}
}

func TestMultiOutputFormattingUnchanged(t *testing.T) {
	hub := newEventHub(100, 1024*1024)
	o := newMultiOutput(8, false)
	o.hub = hub

	var buf bytes.Buffer
	// Capture via replacing stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w

	proc := &process{Name: "web", Color: 3}
	o.WriteLine(proc, []byte("line"))
	o.Stop()
	w.Close()
	os.Stdout = old

	io.Copy(&buf, r)
	r.Close()

	got := buf.String()
	wantPrefix := "\033[1;38;5;3mweb     \033[0m | line\n"
	if got != wantPrefix {
		t.Fatalf("format changed\ngot:  %q\nwant: %q", got, wantPrefix)
	}
}
