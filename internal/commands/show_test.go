package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

func TestShowRequestArgs(t *testing.T) {
	cases := []struct {
		r    showRequest
		want []string
	}{
		{showRequest{selector: "stg_orders", limit: 20, target: "prod"},
			[]string{"show", "--select", "stg_orders", "--limit", "20", "--target", "prod", "--no-write-json"}},
		{showRequest{selector: "stg_orders", inline: builtSQL("stg_orders")},
			[]string{"show", "--inline", "select * from {{ ref('stg_orders') }}", "--no-write-json"}},
		{showRequest{info: "models", limit: 50},
			[]string{"show", "--info", "models", "--limit", "50", "--no-write-json"}},
	}
	for _, c := range cases {
		if got := c.r.args(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("args = %q, want %q", got, c.want)
		}
	}
}

func TestFailedTests(t *testing.T) {
	data := `{"results": [
    {"unique_id": "model.proj.stg_orders", "status": "success", "message": "SUCCESS 1"},
    {"unique_id": "test.proj.not_null_stg_orders_id.abc123", "status": "fail", "message": "Got 3 results,\n configured to fail if != 0"},
    {"unique_id": "test.proj.unique_stg_orders_id.def456", "status": "warn", "message": "Got 1 result"},
    {"unique_id": "test.proj.accepted_values_status.ghi789", "status": "pass", "message": null},
    {"unique_id": "test.proj.assert_positive_totals", "status": "error", "message": "Database Error"},
    {"unique_id": "unit_test.proj.stg_orders.test_dates", "status": "fail", "message": "actual differs from expected"}
  ]}`
	var rr dbt.RunResults
	if err := json.Unmarshal([]byte(data), &rr); err != nil {
		t.Fatal(err)
	}
	var got [][]string
	for _, it := range failedTests(rr) {
		got = append(got, []string{it.Kind, it.Selector, it.Cells[0].Color, it.Cells[2].Text})
	}
	want := [][]string{
		{"test", "not_null_stg_orders_id", "Red", "fail: Got 3 results, configured to fail if != 0"},
		{"test", "unique_stg_orders_id", "Yellow", "warn: Got 1 result"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("failedTests = %q, want %q", got, want)
	}
}

func TestFindAnalyses(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// without analysis-paths, dbt treats nothing as an analysis
	write("dbt_project.yml", "name: p\n")
	write("analyses/adhoc.sql", "select 1")
	if got, err := findAnalyses(dir); err != nil || len(got) != 0 {
		t.Errorf("findAnalyses without analysis-paths = %+v, %v; want none", got, err)
	}

	write("dbt_project.yml", "name: p\nanalysis-paths: [\"analyses\", \"extra\", \"missing\"]\n")
	write("analyses/finance/Revenue.SQL", "select 2")
	write("analyses/notes.md", "not an analysis")
	write("extra/check.sql", "select 3")
	got, err := findAnalyses(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []dbt.File{
		{Path: "analyses/adhoc.sql", Name: "adhoc.sql", Directory: "analyses", Model: "adhoc"},
		{Path: "analyses/finance/Revenue.SQL", Name: "Revenue.SQL", Directory: "analyses/finance", Model: "Revenue"},
		{Path: "extra/check.sql", Name: "check.sql", Directory: "extra", Model: "check"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findAnalyses = %+v, want %+v", got, want)
	}
}

func TestShowList(t *testing.T) {
	tests := []ui.PickItem{{Name: "not_null_id", Selector: "not_null_id", Kind: "test"}}
	models := []dbt.File{{Path: "models/stg/stg_orders.sql", Directory: "models/stg", Model: "stg_orders"}}
	analyses := []dbt.File{{Path: "analyses/revenue.sql", Directory: "analyses", Model: "revenue"}}
	var got [][]string
	for _, it := range showList(tests, models, analyses) {
		got = append(got, []string{it.Kind, it.Selector, it.Search})
	}
	want := [][]string{
		{"test", "not_null_id", ""},
		{"model", "stg_orders", "stg_orders models/stg/stg_orders.sql"},
		{"analysis", "revenue", "revenue analyses/revenue.sql"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("showList = %q, want %q", got, want)
	}
}
