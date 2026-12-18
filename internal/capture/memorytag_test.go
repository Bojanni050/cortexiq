package capture

import (
	"strings"
	"testing"
)

func TestStripInjectedMemory(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"no markers", "gewone vraag", "gewone vraag"},
		{"balanced block", "voor" + MemoryTagOpen + "\ngeheim\n" + MemoryTagClose + "na", "voorna"},
		{"block on its own line", "vraag\n" + MemoryTagOpen + "\nfeiten\n" + MemoryTagClose + "\nantwoord", "vraag\n\nantwoord"},
		{"unclosed block runs to the end", "vraag" + MemoryTagOpen + "afgekapt", "vraag"},
		{"two blocks", "a" + MemoryTagOpen + "x" + MemoryTagClose + "b" + MemoryTagOpen + "y" + MemoryTagClose + "c", "abc"},
		{"only a block", MemoryTagOpen + "x" + MemoryTagClose, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := StripInjectedMemory(c.in); got != c.want {
				t.Errorf("StripInjectedMemory(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestStripInjectedMemoryMultilineBlock(t *testing.T) {
	in := "Wat is de status?\n" + MemoryTagOpen + "\nline een\nline twee\n" + MemoryTagClose
	got := StripInjectedMemory(in)
	if strings.Contains(got, "line een") || !strings.Contains(got, "Wat is de status?") {
		t.Errorf("got %q", got)
	}
}
