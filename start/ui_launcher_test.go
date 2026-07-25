package start

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRewriteStartArgsForMaster(t *testing.T) {
	got, err := RewriteStartArgsForMaster([]string{"overmind", "start", "--ui", "-f", "Procfile"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"overmind", "start", "--daemonize", "-f", "Procfile"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestRewriteStartArgsStripsShortUI(t *testing.T) {
	got, err := RewriteStartArgsForMaster([]string{"overmind", "s", "-u", "-T"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != "overmind" || got[1] != "s" || got[2] != "--daemonize" || got[3] != "-T" {
		t.Fatalf("got %v", got)
	}
}

func TestRewriteStartArgsKeepsExistingDaemonize(t *testing.T) {
	// --ui with --daemonize is rejected by Handler; rewrite still shouldn't duplicate.
	got, err := RewriteStartArgsForMaster([]string{"overmind", "start", "-D", "--ui"})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, a := range got {
		if a == "--daemonize" || a == "-D" {
			count++
		}
		if a == "--ui" || a == "-u" {
			t.Fatal("ui flag should be stripped")
		}
	}
	if count != 1 {
		t.Fatalf("daemonize count=%d in %v", count, got)
	}
}

func TestWaitForSocket(t *testing.T) {
	sock := filepath.Join(os.TempDir(), "om-wait-"+time.Now().Format("150405.000000000")+".sock")
	defer os.Remove(sock)

	errCh := make(chan error, 1)
	go func() {
		errCh <- WaitForSocket("unix", sock, 2*time.Second)
	}()

	time.Sleep(100 * time.Millisecond)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
}

func TestWaitForSocketTimeout(t *testing.T) {
	sock := filepath.Join(os.TempDir(), "om-missing.sock")
	os.Remove(sock)
	err := WaitForSocket("unix", sock, 200*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout")
	}
}
