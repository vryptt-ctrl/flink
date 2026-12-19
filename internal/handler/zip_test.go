package handler

import "testing"

func TestSafeZipEntryName(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"docs/a.txt", "docs/a.txt", true},
		{"/docs/a.txt", "docs/a.txt", true},
		{`docs\a.txt`, "docs/a.txt", true},
		{"docs/./a.txt", "docs/a.txt", true},
		{"docs/../evil.txt", "", false},
		{"C:/evil.txt", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := safeZipEntryName(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("safeZipEntryName(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
