package textdiff

import "testing"

func TestDiff(t *testing.T) {
	tests := []struct {
		name, old, new, want string
	}{
		{"equal", "a\nb\n", "a\nb\n", "  a\n  b\n"},
		{"middle changed", "a\nb\nc\n", "a\nB\nc\n", "  a\n- b\n+ B\n  c\n"},
		{"added at end", "a\n", "a\nb\nc\n", "  a\n+ b\n+ c\n"},
		{"removed at start", "a\nb\nc\n", "c\n", "- a\n- b\n  c\n"},
		{"both empty", "", "", ""},
		{"old empty", "", "a\n", "+ a\n"},
		{"new empty", "a\n", "", "- a\n"},
		{"trailing newline adds no line", "a\nb", "a\nb\n", "  a\n  b\n"},
		{"CRLF not normalised", "a\r\nb\n", "a\nb\n", "- a\r\n+ a\n  b\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Diff(tt.old, tt.new); got != tt.want {
				t.Errorf("Diff(%q, %q) = %q, want %q", tt.old, tt.new, got, tt.want)
			}
		})
	}
}
