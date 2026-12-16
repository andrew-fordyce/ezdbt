package commands

import (
	"encoding/json"
	"reflect"
	"testing"

	"ezdbt/internal/dbt"
)

func TestRunResultsRetryRows(t *testing.T) {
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
	var rr dbt.RunResults
	if err := json.Unmarshal([]byte(data), &rr); err != nil {
		t.Fatal(err)
	}
	rows, counts := retryRows(rr)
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
}
