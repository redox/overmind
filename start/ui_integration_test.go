package start

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

func TestUIMasterWatchControlSmoke(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not available")
	}

	dir := t.TempDir()
	procfile := filepath.Join(dir, "Procfile")
	content := "web: sh -c 'while true; do echo web-line; sleep 0.2; done'\n" +
		"worker: sh -c 'while true; do echo worker-line; sleep 0.2; done'\n"
	if err := os.WriteFile(procfile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	sock := filepath.Join(os.TempDir(), fmt.Sprintf("om-it-%d.sock", time.Now().UnixNano()))
	defer os.Remove(sock)

	h := &Handler{
		Procfile:          procfile,
		Root:              dir,
		SocketPath:        sock,
		Network:           "unix",
		Timeout:           2,
		Shell:             "sh",
		PortBase:          18000,
		PortStep:          100,
		FormationPortStep: 10,
		AnyCanDie:         true,
	}

	cmd, err := newCommand(h)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = cmd.Run()
	}()

	if err := WaitForSocket("unix", sock, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	defer cmd.Quit()

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	fmt.Fprintln(conn, "watch 1")
	dec := json.NewDecoder(conn)

	var frame protocol.WatchFrame
	if err := dec.Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "snapshot" || frame.Snapshot == nil || len(frame.Snapshot.Processes) != 2 {
		t.Fatalf("snapshot: %+v", frame)
	}

	sawLog := false
	deadline := time.After(5 * time.Second)
	for !sawLog {
		var live protocol.WatchFrame
		errCh := make(chan error, 1)
		go func() { errCh <- dec.Decode(&live) }()
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatal(err)
			}
			if live.Type == "event" && live.Event != nil && live.Event.Type == protocol.EventTypeLog {
				sawLog = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for log event")
		}
	}
	conn.Close()

	// restart web
	cconn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(cconn, "control 1 restart web")
	var res protocol.ControlResult
	if err := json.NewDecoder(cconn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	cconn.Close()
	if !res.OK {
		t.Fatalf("restart: %+v", res)
	}

	// stop worker
	cconn, err = net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(cconn, "control 1 stop worker")
	if err := json.NewDecoder(cconn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	cconn.Close()
	if !res.OK {
		t.Fatalf("stop: %+v", res)
	}

	// reattach watch (history after lastSeq)
	cconn, err = net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(cconn, "watch 1 %d\n", frame.Snapshot.LastSeq)
	if err := json.NewDecoder(cconn).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	cconn.Close()
	if frame.Type != "snapshot" {
		t.Fatalf("reattach frame: %+v", frame)
	}

	// quit
	cconn, err = net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(cconn, "control 1 quit")
	if err := json.NewDecoder(cconn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	cconn.Close()
	if !res.OK {
		t.Fatalf("quit: %+v", res)
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("master did not exit after quit")
	}
}
