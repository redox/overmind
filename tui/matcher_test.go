package tui

import (
	"reflect"
	"testing"
)

func TestRankSubsequencePrefersTightEarlyMatches(t *testing.T) {
	candidates := []string{"api-worker", "worker", "wire", "web"}

	got := rankSubsequence("wr", candidates)
	var indexes []int
	for _, match := range got {
		indexes = append(indexes, match.Index)
	}

	want := []int{2, 1, 0}
	if !reflect.DeepEqual(indexes, want) {
		t.Fatalf("ranked indexes = %v, want %v", indexes, want)
	}
}

func TestRankSubsequenceIsUnicodeAwareAndStable(t *testing.T) {
	candidates := []string{"界面-worker", "界-watcher", "界-watcher"}

	got := rankSubsequence("界w", candidates)
	if len(got) != 3 {
		t.Fatalf("matches = %v", got)
	}
	if got[0].Index != 1 || got[1].Index != 2 || got[2].Index != 0 {
		t.Fatalf("rank order = [%d %d %d]", got[0].Index, got[1].Index, got[2].Index)
	}
	if !reflect.DeepEqual(got[0].Positions, []int{0, 2}) {
		t.Fatalf("unicode rune positions = %v, want [0 2]", got[0].Positions)
	}
}

func TestRankSubsequenceEmptyQueryPreservesOrder(t *testing.T) {
	got := rankSubsequence("", []string{"worker", "web", "api"})
	for i, match := range got {
		if match.Index != i {
			t.Fatalf("match %d index = %d", i, match.Index)
		}
	}
}

func TestRankCommandsPrefersConciseCommand(t *testing.T) {
	commands := []paletteCommand{
		{id: commandRestartSelected, title: "Restart selected process"},
		{id: commandRestartAll, title: "Restart all"},
		{id: commandStopAll, title: "Stop all running"},
	}

	got := rankCommands("ra", commands)
	if len(got) < 2 {
		t.Fatalf("ranked commands = %v", got)
	}
	if got[0].id != commandRestartAll || got[1].id != commandRestartSelected {
		t.Fatalf("rank order = %q, %q", got[0].id, got[1].id)
	}
}

func TestRankCommandsUsesWordInitials(t *testing.T) {
	commands := []paletteCommand{
		{id: commandRestartAll, title: "Restart all"},
		{id: commandRestartSelected, title: "Restart selected process"},
	}

	got := rankCommands("rs", commands)
	if len(got) != 2 || got[0].id != commandRestartSelected {
		t.Fatalf("ranked commands = %v", got)
	}
}
