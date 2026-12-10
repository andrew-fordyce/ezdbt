package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestStateExplainRequestArgs(t *testing.T) {
	r := stateExplainRequest{logFile: "logs/state/run1.jsonl"}
	want := []string{"state", "explain", "--log-file", "logs/state/run1.jsonl", "--verbose", "-s", "customers orders"}
	if got := r.args(true, "customers orders"); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	plain := stateExplainRequest{}
	if got, want := plain.args(false, ""), []string{"state", "explain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("plain args = %q, want %q", got, want)
	}
}

func TestParseStateExplain(t *testing.T) {
	out := "Running with dbt=2.0.1\r\n" +
		"SKIP_EXECUTION model.jaffle_shop.customers - model was a no-op because its query is up to date and its upstream data is within freshness tolerance\r\n" +
		"READY_TO_EXECUTE model.jaffle_shop.orders - model was executed because the view definition is newer than the cached execution\r\n" +
		"UNKNOWN unit_test.jaffle_shop.orders.test_order_items_compute_to_bools_correctly - dbt State explain details unavailable\r\n" +
		"\r\n" +
		"Done.\r\n"
	got := parseStateExplain(out)
	want := []stateExplainResult{
		{"SKIP_EXECUTION", "model.jaffle_shop.customers", "model was a no-op because its query is up to date and its upstream data is within freshness tolerance"},
		{"READY_TO_EXECUTE", "model.jaffle_shop.orders", "model was executed because the view definition is newer than the cached execution"},
		{"UNKNOWN", "unit_test.jaffle_shop.orders.test_order_items_compute_to_bools_correctly", "dbt State explain details unavailable"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseStateExplain =\n%+v\nwant\n%+v", got, want)
	}
	if got, want := want[0].name(), "customers"; got != want {
		t.Errorf("name() = %q, want %q", got, want)
	}
	if got, want := want[2].name(), "orders.test_order_items_compute_to_bools_correctly"; got != want {
		t.Errorf("unit_test name() = %q, want %q", got, want)
	}
}

func TestDecisionColor(t *testing.T) {
	cases := map[string]string{
		"SKIP_EXECUTION":   "DarkGray",
		"READY_TO_EXECUTE": "Cyan",
		"CLONE_EXECUTION":  "Magenta",
		"UNKNOWN":          "Yellow",
		"SOMETHING_ELSE":   "Gray",
	}
	for decision, want := range cases {
		if got := decisionColor(decision); got != want {
			t.Errorf("decisionColor(%q) = %q, want %q", decision, got, want)
		}
	}
}

func TestFindStateLogFiles(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "logs", "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, mod time.Time) {
		path := filepath.Join(stateDir, name)
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(path, mod, mod)
	}
	now := time.Now()
	write("responses_1.jsonl", now.Add(-time.Hour))
	write("responses_2.jsonl", now)
	write("notes.txt", now) // not .jsonl, left out

	got := findStateLogFiles(dir)
	if len(got) != 2 {
		t.Fatalf("findStateLogFiles returned %d files, want 2: %+v", len(got), got)
	}
	if got[0].path != "logs/state/responses_2.jsonl" || got[1].path != "logs/state/responses_1.jsonl" {
		t.Errorf("findStateLogFiles = %+v, want responses_2 then responses_1 (newest first)", got)
	}

	if found := findStateLogFiles(t.TempDir()); found != nil {
		t.Errorf("findStateLogFiles with no logs/state = %+v, want nil", found)
	}
}
