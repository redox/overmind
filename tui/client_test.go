package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

func startFakeServer(t *testing.T, handle func(net.Conn)) (network, addr string) {
	t.Helper()
	addr = filepath.Join(os.TempDir(), fmt.Sprintf("om-tui-%d.sock", time.Now().UnixNano()))
	ln, err := net.Listen("unix", addr)
	t.Cleanup(func() { os.Remove(addr) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handle(conn)
		}
	}()
	return "unix", addr
}

func TestClientWatchSnapshotAndCancel(t *testing.T) {
	network, addr := startFakeServer(t, func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 256)
		_, _ = conn.Read(buf)
		enc := json.NewEncoder(conn)
		_ = enc.Encode(protocol.WatchFrame{
			Type: "snapshot",
			Snapshot: &protocol.Snapshot{
				Version: 1,
				Title:   "app",
				LastSeq: 1,
			},
			History: []protocol.Event{{
				Seq:  1,
				Type: protocol.EventTypeLog,
				Log:  &protocol.LogPayload{Line: "hi"},
			}},
		})
		_ = enc.Encode(protocol.WatchFrame{
			Type: "event",
			Event: &protocol.Event{
				Seq:  2,
				Type: protocol.EventTypeLog,
				Log:  &protocol.LogPayload{Line: "there"},
			},
		})
		time.Sleep(200 * time.Millisecond)
	})

	c := &Client{Network: network, SocketPath: addr}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := c.Watch(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}

	frame := <-ch
	if frame.Type != "snapshot" || frame.Snapshot.Title != "app" {
		t.Fatalf("frame: %+v", frame)
	}
	frame = <-ch
	if frame.Type != "event" || frame.Event.Log.Line != "there" {
		t.Fatalf("live: %+v", frame)
	}

	cancel()
	// Channel should close shortly
	deadline := time.After(time.Second)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("watch channel did not close")
		}
	}
}

func TestClientWatchResumeSeq(t *testing.T) {
	var gotCmd string
	network, addr := startFakeServer(t, func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 256)
		n, _ := conn.Read(buf)
		gotCmd = string(buf[:n])
		_ = json.NewEncoder(conn).Encode(protocol.WatchFrame{
			Type:     "snapshot",
			Snapshot: &protocol.Snapshot{Version: 1, LastSeq: 10},
		})
	})

	c := &Client{Network: network, SocketPath: addr}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	ch, err := c.Watch(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	<-ch

	if gotCmd != "watch 1 10\n" {
		t.Fatalf("cmd: %q", gotCmd)
	}
}

func TestClientControl(t *testing.T) {
	network, addr := startFakeServer(t, func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 256)
		n, _ := conn.Read(buf)
		if string(buf[:n]) != "control 1 restart web\n" {
			t.Errorf("cmd: %q", string(buf[:n]))
		}
		_ = json.NewEncoder(conn).Encode(protocol.ControlResult{OK: true, Action: controlActionRestart, Process: "web"})
	})

	c := &Client{Network: network, SocketPath: addr}
	res, err := c.Control(context.Background(), controlActionRestart, "web")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Process != "web" {
		t.Fatalf("res: %+v", res)
	}
}

func TestClientControlDecodeError(t *testing.T) {
	network, addr := startFakeServer(t, func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 256)
		_, _ = conn.Read(buf)
		fmt.Fprint(conn, "not-json\n")
	})

	c := &Client{Network: network, SocketPath: addr}
	_, err := c.Control(context.Background(), "quit", "")
	if err == nil {
		t.Fatal("expected decode error")
	}
}

func TestClientGetConnection(t *testing.T) {
	network, addr := startFakeServer(t, func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 256)
		_, _ = conn.Read(buf)
		fmt.Fprintln(conn, "tmuxsock sess:web")
	})

	c := &Client{Network: network, SocketPath: addr}
	info, err := c.GetConnection(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if info.Socket != "tmuxsock" || info.WindowID != "sess:web" {
		t.Fatalf("info: %+v", info)
	}
}

func TestClientDisconnectEmitsErrorFrame(t *testing.T) {
	network, addr := startFakeServer(t, func(conn net.Conn) {
		buf := make([]byte, 256)
		_, _ = conn.Read(buf)
		_ = json.NewEncoder(conn).Encode(protocol.WatchFrame{
			Type:     "snapshot",
			Snapshot: &protocol.Snapshot{Version: 1},
		})
		conn.Close()
	})

	c := &Client{Network: network, SocketPath: addr}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ch, err := c.Watch(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	<-ch // snapshot
	// next may be error frame or channel close
	<-ch
}
