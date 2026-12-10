package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestRunResultsRetryRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run_results.json")
	data := `{
  "metadata": {"generated_at": "2026-11-30T09:00:00.123456Z"},
  "args": {"which": "build", "invocation_command": "dbt build --select stg_orders+"},
  "results": [
    {"unique_id": "model.proj.stg_orders", "status": "success", "message": "SUCCESS 1"},
    {"unique_id": "test.proj.not_null_stg_orders_id.abc123", "status": "fail", "message": "Got 3 results,\n configured to fail if != 0"},
    {"unique_id": "model.proj.fct_orders", "status": "skipped", "message": null},
    {"unique_id": "test.proj.unique_stg_orders_id.def456", "status": "warn", "message": "Got 1 result"},
    {"unique_id": "source.proj.crm.customers", "status": "runtime error", "message": "Database Error"}
  ]
}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	rr, ok := readRunResults(path, time.Time{})
	if !ok {
		t.Fatal("readRunResults failed")
	}
	if got, want := rr.command(), "dbt build --select stg_orders+"; got != want {
		t.Errorf("command = %q, want %q", got, want)
	}
	rows, counts := rr.retryRows()
	var got [][]string
	for _, r := range rows {
		got = append(got, []string{r[0].Text, r[1].Text, r[2].Text, r[3].Text})
	}
	want := [][]string{
		{"fail", "test", "not_null_stg_orders_id", "Got 3 results, configured to fail if != 0"},
		{"skipped", "model", "fct_orders", "skipped because something upstream failed"},
		{"runtime error", "source", "crm.customers", "Database Error"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("retryRows = %q, want %q", got, want)
	}
	if counts["warn"] != 1 || counts["success"] != 1 {
		t.Errorf("counts = %v", counts)
	}
	if _, ok := readRunResults(path, time.Now().Add(time.Minute)); ok {
		t.Error("results older than since should be ignored")
	}
}
