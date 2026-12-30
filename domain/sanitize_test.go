package domain

import "testing"

// ---------------------------------------------------------------------------
// SanitizeLog — the REAL implementation lives in domain and must be covered
// (95% gate). These table cases exercise the full control-character map.
// ---------------------------------------------------------------------------

func TestSanitizeLog(t *testing.T) {
	t.Parallel()

	// Control chars 0x00-0x08 (tab 0x09 is preserved, 0x0a is removed),
	// 0x0b-0x1f, and 0x7f must all be stripped.
	ctrlLower := "\x00\x01\x02\x03\x04\x05\x06\x07\x08"   // 0x00-0x08
	ctrlUpper := "\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13" + // 0x0b-0x13
		"\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f" // 0x14-0x1f

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty string", "", ""},
		{"printable preserved", "hello world", "hello world"},
		{"horizontal tab preserved", "a\tb", "a\tb"},
		{"newline stripped", "line1\nline2", "line1line2"},
		{"carriage return stripped", "a\rb", "ab"},
		{"DEL control char stripped", "a\x7fb", "ab"},
		{"control char 0x01 stripped", "a\x01b", "ab"},
		{"control range 0x00-0x08 stripped", ctrlLower, ""},
		{"control range 0x0b-0x1f stripped", ctrlUpper, ""},
		{"only control chars removed", "\x00\x01\x02", ""},
		{"unicode preserved", "привет", "привет"},
		{"mixed printable and control", "a\t\x01b\x7fc\n", "a\tbc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := SanitizeLog(tt.in); got != tt.want {
				t.Errorf("SanitizeLog(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
