package start

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
)

func testCommandCenterFixed(t *testing.T) (*commandCenter, *command, string) {
	t.Helper()

	sock := filepath.Join(os.TempDir(), fmt.Sprintf("om-cc-%d.sock", time.Now().UnixNano()))
	t.Cleanup(func() { os.Remove(sock) })

	hub := newEventHub(100, 1024*1024)
	out := newMultiOutput(6, false)
	out.hub = hub

	cmd := &command{
		title:    "testapp",
		hub:      hub,
		output:   out,
		stopTrig: make(chan os.Signal, 1),
	}

	p := &process{
		Name:   "web",
		Color:  2,
		hub:    hub,
		state:  protocol.ProcessStateRunning,
		tmux:   &tmuxClient{Socket: "sock", Session: "sess"},
		output: out,
	}
	p.pid = 42
	cmd.processes = []*process{p}

	cc := newCommandCenter(cmd, sock, "unix")
	if err := cc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cc.Stop()
		out.Stop()
	})

	return cc, cmd, sock
}

func TestCommandCenterStatusStillWorks(t *testing.T) {
	_, _, sock := testCommandCenterFixed(t)

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "status")
	data, err := io.ReadAll(conn)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, "PROCESS") || !strings.Contains(out, "web") || !strings.Contains(out, "running") {
		t.Fatalf("status output: %q", out)
	}
}

func TestCommandCenterWatchAndControl(t *testing.T) {
	_, cmd, sock := testCommandCenterFixed(t)

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "watch 1")
	dec := json.NewDecoder(conn)

	var frame protocol.WatchFrame
	if err := dec.Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "snapshot" || frame.Snapshot == nil || frame.Snapshot.Title != "testapp" {
		t.Fatalf("snapshot: %+v", frame)
	}
	if len(frame.Snapshot.Processes) != 1 || frame.Snapshot.Processes[0].Name != "web" {
		t.Fatalf("processes: %+v", frame.Snapshot.Processes)
	}

	cmd.hub.PublishLog("web", "hello")

	deadline := time.After(2 * time.Second)
	for {
		var live protocol.WatchFrame
		errCh := make(chan error, 1)
		go func() { errCh <- dec.Decode(&live) }()
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatal(err)
			}
			if live.Type == "event" && live.Event != nil && live.Event.Log != nil && live.Event.Log.Line == "hello" {
				goto doneWatch
			}
		case <-deadline:
			t.Fatal("timed out waiting for live event")
		}
	}
doneWatch:

	cconn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer cconn.Close()
	fmt.Fprintln(cconn, "control 1 restart web")
	var res protocol.ControlResult
	if err := json.NewDecoder(cconn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Action != "restart" || res.Process != "web" {
		t.Fatalf("control result: %+v", res)
	}
}

func TestCommandCenterRejectsBadWatchVersion(t *testing.T) {
	_, _, sock := testCommandCenterFixed(t)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "watch 99")
	var frame protocol.WatchFrame
	if err := json.NewDecoder(conn).Decode(&frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "error" || frame.Error == "" {
		t.Fatalf("frame: %+v", frame)
	}
}

func TestCommandCenterControlUnknownProcess(t *testing.T) {
	_, _, sock := testCommandCenterFixed(t)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "control 1 stop missing")
	var res protocol.ControlResult
	if err := json.NewDecoder(conn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Error != "unknown process" {
		t.Fatalf("result: %+v", res)
	}
}

func TestCommandCenterControlBadAction(t *testing.T) {
	_, _, sock := testCommandCenterFixed(t)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "control 1 dance web")
	var res protocol.ControlResult
	if err := json.NewDecoder(conn).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Error != "unknown action" {
		t.Fatalf("result: %+v", res)
	}
}

func TestCommandCenterEchoStillWorks(t *testing.T) {
	_, cmd, sock := testCommandCenterFixed(t)

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	fmt.Fprintln(conn, "echo")
	time.Sleep(50 * time.Millisecond)
	cmd.output.WriteBoldLinef(nil, "ping")

	scanner := bufio.NewScanner(conn)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	found := false
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "ping") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("echo missing ping; err=%v", scanner.Err())
	}
}
