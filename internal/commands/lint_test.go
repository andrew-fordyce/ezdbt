package commands

import (
	"slices"
	"testing"
)

func TestLintRequestArgs(t *testing.T) {
	r := lintRequest{paths: []string{"models/a.sql", "models/staging"}, rules: "CP01,RF03", excludeRules: "LT05", renderMode: "turbo"}
	want := []string{"lint", "models/staging", "--fix", "--rules", "CP01,RF03", "--exclude-rules", "LT05", "--jinja-render-mode", "turbo"}
	if got := r.args(r.targets()[1], true); !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	// --changed (or the whole project) is one run with no path
	changed := lintRequest{changed: true, config: "ci/.sqlfluff"}
	if got := changed.targets(); len(got) != 1 || !slices.Equal(changed.args(got[0], false), []string{"lint", "--changed", "--config", "ci/.sqlfluff"}) {
		t.Errorf("changed targets = %q, args = %q", got, changed.args(got[0], false))
	}
}
