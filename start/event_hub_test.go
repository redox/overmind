package start

import (
	"sync"
	"testing"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

func TestEventHubPublishAssignsMonotonicSeq(t *testing.T) {
	h := newEventHub(10, 1024)

	e1 := h.PublishLog("web", "one")
	e2 := h.PublishLog("web", "two")
	e3 := h.PublishState("web", protocol.ProcessStateRunning, 1, nil)

	if e1.Seq != 1 || e2.Seq != 2 || e3.Seq != 3 {
		t.Fatalf("seqs: %d %d %d", e1.Seq, e2.Seq, e3.Seq)
	}
	if e1.Type != protocol.EventTypeLog || e1.Log.Line != "one" {
		t.Fatalf("log event: %+v", e1)
	}
	if e3.Type != protocol.EventTypeState || e3.State.State != protocol.ProcessStateRunning {
		t.Fatalf("state event: %+v", e3)
	}
}

func TestEventHubEvictsByCount(t *testing.T) {
	h := newEventHub(3, 1024*1024)

	h.PublishLog("web", "a")
	h.PublishLog("web", "b")
	h.PublishLog("web", "c")
	h.PublishLog("web", "d")

	_, history, _ := h.Subscribe(0)
	if len(history) != 3 {
		t.Fatalf("history len: got %d want 3", len(history))
	}
	if history[0].Log.Line != "b" || history[2].Log.Line != "d" {
		t.Fatalf("history lines: %+v", history)
	}
}

func TestEventHubEvictsByBytes(t *testing.T) {
	// Each log event is roughly small; use a tight byte budget.
	h := newEventHub(1000, 80)

	h.PublishLog("web", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	h.PublishLog("web", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	h.PublishLog("web", "cccccccccccccccccccccccccccccccc")

	_, history, _ := h.Subscribe(0)
	if len(history) == 0 {
		t.Fatal("expected some history retained")
	}
	for _, e := range history {
		if e.Log.Line == "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
			t.Fatalf("oldest large event should have been evicted: %+v", history)
		}
	}
}

func TestEventHubMergedOrderingAcrossStreams(t *testing.T) {
	h := newEventHub(100, 1024*1024)

	h.PublishLog("web", "w1")
	h.PublishLog("worker", "k1")
	h.PublishLog(systemStream, "s1")
	h.PublishLog("web", "w2")

	_, history, _ := h.Subscribe(0)
	if len(history) != 4 {
		t.Fatalf("history len: %d", len(history))
	}
	for i := 1; i < len(history); i++ {
		if history[i].Seq <= history[i-1].Seq {
			t.Fatalf("history not ordered by seq: %+v", history)
		}
	}
}

func TestEventHubSubscribeAfterSeq(t *testing.T) {
	h := newEventHub(100, 1024*1024)

	h.PublishLog("web", "a")
	h.PublishLog("web", "b")
	e3 := h.PublishLog("web", "c")

	_, history, _ := h.Subscribe(e3.Seq - 1)
	if len(history) != 1 || history[0].Log.Line != "c" {
		t.Fatalf("resume history: %+v", history)
	}
}

func TestEventHubGapFreeHandoff(t *testing.T) {
	h := newEventHub(100, 1024*1024)

	h.PublishLog("web", "before")

	ch, history, hw := h.Subscribe(0)
	defer h.Unsubscribe(ch)

	if len(history) != 1 || history[0].Log.Line != "before" {
		t.Fatalf("history: %+v", history)
	}
	if hw != history[0].Seq {
		t.Fatalf("high water: got %d want %d", hw, history[0].Seq)
	}

	go func() {
		h.PublishLog("web", "live")
	}()

	select {
	case e := <-ch:
		if e.Log.Line != "live" {
			t.Fatalf("live event: %+v", e)
		}
		if e.Seq != history[0].Seq+1 {
			t.Fatalf("gap between history and live: hist=%d live=%d", history[0].Seq, e.Seq)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for live event")
	}
}

func TestEventHubConcurrentPublishSubscribe(t *testing.T) {
	h := newEventHub(1000, 1024*1024)

	ch, _, _ := h.Subscribe(0)
	defer h.Unsubscribe(ch)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				h.PublishLog("web", "x")
			}
		}()
	}
	wg.Wait()

	seen := make(map[uint64]bool)
	deadline := time.After(2 * time.Second)
	for len(seen) < 400 {
		select {
		case e := <-ch:
			if seen[e.Seq] {
				t.Fatalf("duplicate seq %d", e.Seq)
			}
			seen[e.Seq] = true
		case <-deadline:
			if len(seen) == 0 {
				t.Fatal("received no live events")
			}
			return
		}
	}
}
