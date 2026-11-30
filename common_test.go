package main

import (
	"flag"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseFlagsInterspersed(t *testing.T) {
	tests := []struct {
		args    []string
		max     int
		wantPos []string
		wantX   bool
		ok      bool
	}{
		{[]string{"stg_orders", "-x"}, 1, []string{"stg_orders"}, true, true},
		{[]string{"-x", "stg_orders"}, 1, []string{"stg_orders"}, true, true},
		{[]string{"--", "-x"}, 1, []string{"-x"}, false, true},
		{[]string{"a", "b"}, 1, nil, false, false},
	}
	for _, tt := range tests {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		x := fs.Bool("x", false, "")
		pos, _, ok := parseFlagsInterspersed(fs, tt.args, tt.max)
		if ok != tt.ok || (ok && (!reflect.DeepEqual(pos, tt.wantPos) || *x != tt.wantX)) {
			t.Errorf("parseFlagsInterspersed(%q) = %q, x=%v, ok=%v", tt.args, pos, *x, ok)
		}
	}
}

func TestFlagsForHidesFlagsWithoutUsage(t *testing.T) {
	fs, _ := flagsFor("x")
	fs.Bool("shown", false, "a flag")
	hidden := fs.Bool("hidden", false, "")
	var out strings.Builder
	fs.SetOutput(&out)
	fs.Usage()
	if !strings.Contains(out.String(), "--shown") || strings.Contains(out.String(), "--hidden") {
		t.Errorf("usage = %q, want --shown listed and --hidden left out", out.String())
	}
	if err := fs.Parse([]string{"--hidden"}); err != nil || !*hidden {
		t.Errorf("a hidden flag should still parse: %v", err)
	}
}


func TestModelPaths(t *testing.T) {
	tests := []struct {
		yml  string
		want []string
	}{
		{"name: x\n", []string{"models"}},
		{"model-paths: [\"models\", 'more']  # comment\n", []string{"models", "more"}},
		{"model-paths:\r\n  - models\r\n\r\n  - \"other\"\r\nseed-paths: [seeds]\r\n", []string{"models", "other"}},
	}
	for _, tt := range tests {
		if got := modelPaths(tt.yml); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("modelPaths(%q) = %q, want %q", tt.yml, got, tt.want)
		}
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

func TestParseDbtMajor(t *testing.T) {
	cases := []struct {
		out  string
		want int
	}{
		{"dbt 2.0.1\n", 2},
		{"dbt-fusion 2.0.0-beta.40\n", 2},
		{"Core:\n  - installed: 1.7.6\n  - latest:    1.7.6 - Up to date!\n\nPlugins:\n  - snowflake: 1.7.1 - Up to date!\n", 1},
		{"installed version: 1.0.0\n   latest version: 1.0.0\n", 1},
		{"Cloud CLI - 0.35.7 (fae78a6 2024-01-18T22:34:52Z)\n", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := parseDbtMajor(c.out); got != c.want {
			t.Errorf("parseDbtMajor(%q) = %d, want %d", c.out, got, c.want)
		}
	}
}
