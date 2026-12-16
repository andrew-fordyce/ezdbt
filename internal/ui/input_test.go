package ui

import (
	"bufio"
	"reflect"
	"strings"
	"testing"
)

func withStdin(t *testing.T, input string) {
	t.Helper()
	originalReader, originalTerminal := stdin, stdinIsTerminal
	stdin, stdinIsTerminal = bufio.NewReader(strings.NewReader(input)), false
	t.Cleanup(func() {
		stdin, stdinIsTerminal = originalReader, originalTerminal
	})
}

func TestPrompt(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantOK  bool
		wantOut string
	}{
		{"line ending is removed", "yes\r\n", "yes", true, "Continue: yes\n"},
		{"blank line", "\n", "", true, "Continue: \n"},
		{"last line without newline", "yes", "yes", true, "Continue: yes\n"},
		{"no input", "", "", false, "Continue: \n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			withStdin(t, test.input)
			var got string
			var ok bool
			out := captureStdout(t, func() { got, ok = Prompt("Continue") })
			if got != test.want || ok != test.wantOK {
				t.Errorf("Prompt() = %q, %t; want %q, %t", got, ok, test.want, test.wantOK)
			}
			if out != test.wantOut {
				t.Errorf("Prompt() printed %q, want %q", out, test.wantOut)
			}
		})
	}
}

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

func TestResolveSelectionNew(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		limit       int
		wantSelect  []SelectString
		wantExclude []ExcludeString
		wantReason  string
	}{
		{
			name:  "graph operators",
			input: "+1 2+ @3 ^4+",
			limit: 4,
			wantSelect: []SelectString{
				{Id: 1, Prefix: "+"},
				{Id: 2, Suffix: "+"},
				{Id: 3, Prefix: "@"},
			},
			wantExclude: []ExcludeString{{Id: 4, Suffix: "+"}},
		},
		{
			name:        "range with exclusion",
			input:       "1-3 ^2",
			limit:       3,
			wantSelect:  []SelectString{{Id: 1}, {Id: 3}},
			wantExclude: []ExcludeString{{Id: 2}},
		},
		{
			name:       "duplicates are removed",
			input:      "+1 +1 2",
			limit:      2,
			wantSelect: []SelectString{{Id: 1, Prefix: "+"}, {Id: 2}},
		},
		{
			name:       "invalid token",
			input:      "1 x",
			limit:      2,
			wantReason: "'x' is not a valid ID or range.",
		},
		{
			name:       "out of range",
			input:      "4 0",
			limit:      3,
			wantReason: "ID(s) 0, 4 are out of range (1-3).",
		},
		{
			name:       "reversed and dotted ranges",
			input:      "3-2 4..5",
			limit:      5,
			wantSelect: []SelectString{{Id: 2}, {Id: 3}, {Id: 4}, {Id: 5}},
		},
		{
			name:        "multi-digit IDs keep their operators",
			input:       "+12 10+ ^11+",
			limit:       12,
			wantSelect:  []SelectString{{Id: 10, Suffix: "+"}, {Id: 12, Prefix: "+"}},
			wantExclude: []ExcludeString{{Id: 11, Suffix: "+"}},
		},
		{
			name:       "operators apply to every ID in a range",
			input:      "+1-2+",
			limit:      2,
			wantSelect: []SelectString{{Id: 1, Prefix: "+", Suffix: "+"}, {Id: 2, Prefix: "+", Suffix: "+"}},
		},
		{
			name:       "same ID with different operators is kept",
			input:      "1+ 1",
			limit:      1,
			wantSelect: []SelectString{{Id: 1, Suffix: "+"}, {Id: 1}},
		},
		{
			name:        "excluding an ID drops every selection of it",
			input:       "1+ +1 2 ^1",
			limit:       2,
			wantSelect:  []SelectString{{Id: 2}},
			wantExclude: []ExcludeString{{Id: 1}},
		},
		{
			name:  "empty input selects nothing",
			input: "   ",
			limit: 3,
		},
		{name: "bare caret", input: "^", limit: 1, wantReason: "'^' is not a valid ID or range."},
		{name: "bare plus", input: "+", limit: 1, wantReason: "'+' is not a valid ID or range."},
		{name: "operator in the middle", input: "1+2", limit: 2, wantReason: "'1+2' is not a valid ID or range."},
		{name: "huge range", input: "1-2000000", limit: 1, wantReason: "'1-2000000' is not a valid ID or range."},
		{
			name:       "long out-of-range list is shortened",
			input:      "2-30",
			limit:      1,
			wantReason: "ID(s) 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, ... (9 more) are out of range (1-1).",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			selected, excluded, reason := ResolveSelectionNew(test.input, test.limit)
			if !reflect.DeepEqual(selected, test.wantSelect) ||
				!reflect.DeepEqual(excluded, test.wantExclude) ||
				reason != test.wantReason {
				t.Errorf("ResolveSelectionNew(%q, %d) = %+v, %+v, %q; want %+v, %+v, %q",
					test.input, test.limit, selected, excluded, reason,
					test.wantSelect, test.wantExclude, test.wantReason)
			}
		})
	}
}
