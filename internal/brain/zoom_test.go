package brain

import (
	"strings"
	"testing"
)

func TestClampZoomWindow(t *testing.T) {
	for in, want := range map[int]int{-1: DefaultZoomWindow, 0: DefaultZoomWindow, 1: 1, 7: 7, 10: 10, 11: MaxZoomWindow, 1000: MaxZoomWindow} {
		if got := clampZoomWindow(in); got != want {
			t.Fatalf("clampZoomWindow(%d) = %d; want %d", in, got, want)
		}
	}
}

func TestCutRunes(t *testing.T) {
	if s, cut := cutRunes("kort", 10); s != "kort" || cut {
		t.Fatalf("short text changed: %q %v", s, cut)
	}
	// Runes, not bytes: a cut must never split a multi-byte character.
	s, cut := cutRunes(strings.Repeat("é", 20), 5)
	if !cut || s != strings.Repeat("é", 5) {
		t.Fatalf("cutRunes = %q %v; want five é and cut", s, cut)
	}
	if s, cut := cutRunes("abcde", 5); s != "abcde" || cut {
		t.Fatalf("text of exactly max runes was cut: %q %v", s, cut)
	}
}
