package commands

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
