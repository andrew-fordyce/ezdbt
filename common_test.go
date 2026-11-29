package main

import (
	"flag"
	"io"
	"reflect"
	"slices"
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

func TestDbtArgs(t *testing.T) {
	so := selectOptions{fullRefresh: true, target: "prod", exclude: "tag:slow"}
	if err := so.up.Set("true"); err != nil {
		t.Fatal(err)
	}
	if err := so.down.Set("2"); err != nil {
		t.Fatal(err)
	}
	got := so.dbtArgs("run", []string{"a", "path:models/staging"})
	want := []string{"run", "--select", "+a+2 +path:models/staging+2", "--exclude", "tag:slow", "--full-refresh", "--target", "prod"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dbtArgs(run) = %q, want %q", got, want)
	}
	if got := so.dbtArgs("ls", []string{"a"}); slices.Contains(got, "--full-refresh") {
		t.Errorf("dbtArgs(ls) should not pass --full-refresh: %q", got)
	}
	if err := so.up.Set("0"); err == nil {
		t.Error("depth.Set(\"0\") should fail")
	}

	ff := selectOptions{failFast: true}
	if got, want := ff.dbtArgs("test", []string{"a"}), []string{"test", "--select", "a", "--fail-fast"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dbtArgs(test) = %q, want %q", got, want)
	}
	if got, want := ff.listArgs("test", []string{"a"}), []string{"ls", "--select", "a", "--resource-type", "test"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listArgs(test) = %q, want %q", got, want)
	}
	if got := ff.listArgs("run", []string{"a"}); slices.Contains(got, "--resource-type") {
		t.Errorf("listArgs(run) should not restrict the resource type: %q", got)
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

func TestExactAndFilterItems(t *testing.T) {
	files := []dbtFile{
		{Model: "stg_orders", Path: "models/staging/stg_orders.sql", Directory: "models/staging"},
		{Model: "stg_orders_v2", Path: "models/staging/stg_orders_v2.sql", Directory: "models/staging"},
		{Model: "fct_orders", Path: "models/marts/fct_orders.sql", Directory: "models/marts"},
	}
	if it, ok := exactItem(modelItems(files), "STG_ORDERS"); !ok || it.selector != "stg_orders" {
		t.Errorf("exactItem model = %+v, %v", it, ok)
	}
	if got := filterItems(modelItems(files), "staging"); len(got) != 2 {
		t.Errorf("filterItems by path matched %d, want 2", len(got))
	}
	dirs := dirItems(files)
	if it, ok := exactItem(dirs, `models\marts\`); !ok || it.selector != "path:models/marts" {
		t.Errorf("exactItem dir = %+v, %v", it, ok)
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
