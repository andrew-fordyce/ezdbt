package commands

import (
	"ezdbt/internal/dbt"
	"slices"
	"testing"
)

func TestDocsRequestArgs(t *testing.T) {
	whole := docsRequest{exclude: "tag:slow", emptyCatalog: true}
	if got := whole.generateArgs(); slices.Contains(got, "--select") || !slices.Contains(got, "--empty-catalog") || !slices.Contains(got, "tag:slow") {
		t.Errorf("whole project generateArgs = %q, want no --select, with --exclude and --empty-catalog", got)
	}
	var up dbt.Depth
	if err := up.Set("true"); err != nil {
		t.Fatal(err)
	}
	picked := docsRequest{selectors: []string{"a", "b"}, up: up, target: "prod", port: 8081, noBrowser: true}
	want := []string{"docs", "generate", "--select", "+a +b", "--target", "prod"}
	if got := picked.generateArgs(); !slices.Equal(got, want) {
		t.Errorf("generateArgs = %q, want %q", got, want)
	}
	// serving reads the files already in target/, so the selection and target don't apply to it
	want = []string{"docs", "serve", "--port", "8081", "--no-browser"}
	if got := picked.serveArgs(); !slices.Equal(got, want) {
		t.Errorf("serveArgs = %q, want %q", got, want)
	}
}
