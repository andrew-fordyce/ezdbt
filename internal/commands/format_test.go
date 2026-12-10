package commands

import (
	"slices"
	"testing"
)

func TestFormatRequestArgs(t *testing.T) {
	r := formatRequest{paths: []string{"models/a.sql", "models/staging"}, layout: []string{"indent=2", "commas=leading"}}
	want := []string{"format", "models/a.sql", "--check", "--layout", "indent=2", "--layout", "commas=leading"}
	if got := r.args(r.targets()[0], true); !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	// the whole project is one run with no path, rather than one run per model
	whole := formatRequest{}
	if got := whole.targets(); len(got) != 1 || !slices.Equal(whole.args(got[0], false), []string{"format"}) {
		t.Errorf("whole project targets = %q, args = %q; want a single bare dbt format", got, whole.args(got[0], false))
	}
}
