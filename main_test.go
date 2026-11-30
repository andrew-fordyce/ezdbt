package main

import (
	"reflect"
	"testing"
)

func TestResolveAlias(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"list", "stg"}, []string{"ls", "stg"}},
		{[]string{"fmt", "--check"}, []string{"format", "--check"}},
		{[]string{"env", "show"}, []string{"environment", "show"}},
		{[]string{"state", "explain", "--log-file", "x.jsonl"}, []string{"state-explain", "--log-file", "x.jsonl"}},
		{[]string{"state"}, []string{"state"}},
		{[]string{"run", "list"}, []string{"run", "list"}},
	}
	for _, c := range cases {
		if got := resolveAlias(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("resolveAlias(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
