package ui

import (
	"testing"
	"time"
)

func TestTruncate(t *testing.T) {
	tests := []struct {
		s     string
		limit int
		want  string
	}{
		{"hello", 10, "hello"},
		{"hello world", 8, "hello..."},
		{"test", 0, ""},
		{"ab", 2, "ab"},
		{"abc", 2, "ab"},
	}

	for _, tt := range tests {
		got := Truncate(tt.s, tt.limit)
		if got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", tt.s, tt.limit, got, tt.want)
		}
	}
}

func TestAge(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
	}{
		{0, "0m"},
		{59 * 60, "59m"},
		{time.Hour.Seconds(), "1h 0m"},
		{(3*time.Hour + 20*time.Minute).Seconds(), "3h 20m"},
		{(2*24*time.Hour + 4*time.Hour).Seconds(), "2d 4h"},
	}
	for _, test := range tests {
		if got := Age(test.seconds); got != test.want {
			t.Errorf("Age(%v) = %q, want %q", test.seconds, got, test.want)
		}
	}
}
