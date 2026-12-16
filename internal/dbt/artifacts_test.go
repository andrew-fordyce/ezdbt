package dbt

import (
	"testing"
	"time"

	"ezdbt/internal/dbttest"
)

func TestReadRunResults(t *testing.T) {
	path := dbttest.NewDir(t).WriteFile("run_results.json",
		`{"args":{"which":"build","invocation_command":"dbt build --select stg_orders+"},"results":[{"unique_id":"model.proj.stg_orders","status":"success"}]}`)
	results, ok := ReadRunResults(path, time.Time{})
	if !ok || results.Command() != "dbt build --select stg_orders+" || len(results.Results) != 1 {
		t.Errorf("ReadRunResults = %+v, %v", results, ok)
	}
	if _, ok := ReadRunResults(path, time.Now().Add(time.Minute)); ok {
		t.Error("results older than since should be ignored")
	}
}

func TestReadFreshnessResults(t *testing.T) {
	path := dbttest.NewDir(t).WriteFile("freshness.json",
		`{"results":[{"unique_id":"model.proj.stg_orders","resource_type":"model","status":"Error"},{"unique_id":"source.proj.raw.orders","status":"Pass"}]}`)
	results := ReadFreshnessResults(path, time.Now().Add(-time.Minute))
	if len(results) != 2 || results[0].Status != "error" || ResultName(results[0].UniqueID) != "stg_orders" ||
		results[1].Status != "pass" || results[1].ResourceType != "source" {
		t.Errorf("ReadFreshnessResults = %+v", results)
	}
}

func TestNodeName(t *testing.T) {
	if kind, name := NodeName("source.proj.crm.customers"); kind != "source" || name != "crm.customers" {
		t.Errorf("NodeName = %q, %q", kind, name)
	}
}
