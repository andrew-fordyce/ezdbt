package ui

import "testing"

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
		{"1-10", 5, nil, true},  // out of range
		{"x", 5, nil, true},     // invalid
		{"", 5, []int{}, false}, // empty selection
	}

	for _, tt := range tests {
		ids, reason := ResolveSelection(tt.input, tt.limit)
		if tt.fail {
			if reason == "" {
				t.Errorf("ResolveSelection(%q, %d) expected failure, got %v", tt.input, tt.limit, ids)
			}
		} else {
			if reason != "" {
				t.Errorf("ResolveSelection(%q, %d) got error: %s", tt.input, tt.limit, reason)
				continue
			}
			if len(ids) != len(tt.want) {
				t.Errorf("ResolveSelection(%q, %d) got %v, want %v", tt.input, tt.limit, ids, tt.want)
				continue
			}
			for i, id := range ids {
				if id != tt.want[i] {
					t.Errorf("ResolveSelection(%q, %d) got %v, want %v", tt.input, tt.limit, ids, tt.want)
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
		got := ExpandAllSelection(tt.input, tt.limit)
		if got != tt.want {
			t.Errorf("ExpandAllSelection(%q, %d) = %q, want %q", tt.input, tt.limit, got, tt.want)
		}
	}
}
