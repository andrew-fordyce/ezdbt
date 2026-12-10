package commands

import (
	"slices"
	"testing"
)

func TestBuildRequestListArgsCoversEverything(t *testing.T) {
	// unlike run and compile, a build's preview isn't limited to models: it also tests, seeds and snapshots
	r := buildRequest{selectors: []string{"a"}, fullRefresh: true}
	if got := r.listArgs(); slices.Contains(got, "--resource-type") || slices.Contains(got, "--full-refresh") {
		t.Errorf("listArgs = %q, want no --resource-type or --full-refresh", got)
	}
}
