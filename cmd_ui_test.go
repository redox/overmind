package main

import (
	"testing"

	"github.com/DarthSim/overmind/v2/start"
)

func TestUICommandRewritesToDaemonize(t *testing.T) {
	got, err := start.RewriteStartArgsForMaster([]string{"overmind", "start", "--ui"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range got {
		if a == "--daemonize" {
			found = true
		}
		if a == "--ui" {
			t.Fatal("ui should be removed")
		}
	}
	if !found {
		t.Fatalf("missing daemonize: %v", got)
	}
}
