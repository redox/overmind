package tui

import "testing"

func TestSanitizeKeepsSGR(t *testing.T) {
	in := "\033[1;38;5;2mweb\033[0m | hello"
	got := sanitizeLine(in)
	if got != in {
		t.Fatalf("got %q want %q", got, in)
	}
}

func TestSanitizeStripsUnsafeCSI(t *testing.T) {
	in := "ok\033[2J\033[Hcleared"
	got := sanitizeLine(in)
	if got != "okcleared" {
		t.Fatalf("got %q", got)
	}
}

func TestSanitizeStripsOSC(t *testing.T) {
	in := "a\033]0;title\007b"
	got := sanitizeLine(in)
	if got != "ab" {
		t.Fatalf("got %q", got)
	}
}

func TestSanitizeStripsCR(t *testing.T) {
	got := sanitizeLine("hi\rthere")
	if got != "hithere" {
		t.Fatalf("got %q", got)
	}
}
