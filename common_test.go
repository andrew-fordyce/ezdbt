package main

import (
	"testing"
)

func TestResolveSelection(t *testing.T) {
	tests := []struct {
		input string
		limit int
		want  []int
		fail  bool
	}{
		{"1", 5, []int{1}, false},
		{"1-3", 5, []int{1, 2, 3}, false},
		{"1 3 5", 5, []int{1, 3, 5}, false},
		{"1-5 ^3", 5, []int{1, 2, 4, 5}, false},
		{"1-10", 5, nil, true}, // out of range
		{"x", 5, nil, true},     // invalid
		{"", 5, []int{}, false}, // empty selection
	}

	for _, tt := range tests {
		ids, reason := resolveSelection(tt.input, tt.limit)
		if tt.fail {
			if reason == "" {
				t.Errorf("resolveSelection(%q, %d) expected failure, got %v", tt.input, tt.limit, ids)
			}
		} else {
			if reason != "" {
				t.Errorf("resolveSelection(%q, %d) got error: %s", tt.input, tt.limit, reason)
				continue
			}
			if len(ids) != len(tt.want) {
				t.Errorf("resolveSelection(%q, %d) got %v, want %v", tt.input, tt.limit, ids, tt.want)
				continue
			}
			for i, id := range ids {
				if id != tt.want[i] {
					t.Errorf("resolveSelection(%q, %d) got %v, want %v", tt.input, tt.limit, ids, tt.want)
					break
				}
			}
		}
	}
}

func TestExpandAllSelection(t *testing.T) {
	tests := []struct {
		input string
		limit int
		want  string
	}{
		{"a", 5, "1-5"},
		{"A", 5, "1-5"},
		{"1-3", 5, "1-3"},
		{"", 5, ""},
	}

	for _, tt := range tests {
		got := expandAllSelection(tt.input, tt.limit)
		if got != tt.want {
			t.Errorf("expandAllSelection(%q, %d) = %q, want %q", tt.input, tt.limit, got, tt.want)
		}
	}
}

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
		got := truncate(tt.s, tt.limit)
		if got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.s, tt.limit, got, tt.want)
		}
	}
}
