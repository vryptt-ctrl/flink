package storage

import "testing"

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", true},
		{"/", "", true},
		{"docs", "docs/", true},
		{"/docs/", "docs/", true},
		{"docs/sub", "docs/sub/", true},
		{"docs//sub", "", false},
		{"docs/../sub", "", false},
		{"docs/./sub", "", false},
		{`docs\sub`, "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizePath(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("NormalizePath(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNormalizeKey(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", false},
		{"/", "", false},
		{"a.txt", "a.txt", true},
		{"/docs/a.txt", "docs/a.txt", true},
		{"docs/", "", false},
		{"docs//a.txt", "", false},
		{"docs/../a.txt", "", false},
		{`docs\a.txt`, "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizeKey(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("NormalizeKey(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestDisplayPath(t *testing.T) {
	if got := DisplayPath("docs/sub/"); got != "docs/sub" {
		t.Errorf("DisplayPath = %q, want docs/sub", got)
	}
	if got := DisplayPath(""); got != "" {
		t.Errorf("DisplayPath of empty string = %q", got)
	}
}

func TestNewS3NotConfigured(t *testing.T) {
	if _, err := NewS3(S3Options{}); err != ErrNotConfigured {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}

func TestS3FullPrefix(t *testing.T) {
	s := &S3Store{rootPrefix: "files/"}
	if got := s.fullPrefix("docs/"); got != "files/docs/" {
		t.Errorf("fullPrefix = %q, want files/docs/", got)
	}
	if got := s.relative("files/docs/a.txt"); got != "docs/a.txt" {
		t.Errorf("relative = %q, want docs/a.txt", got)
	}
}
