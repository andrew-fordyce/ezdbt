package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"ezdbt/internal/ui"
)

func TestYamlSources(t *testing.T) {
	content := `version: 2
sources:
  - name: star
    schema: star
    config:
      loaded_at_field: meta__load_datetime
    tables:
      # keep alphabetical
      - name: "claim_dim"
        columns:
          - name: id
      - name: claim_fact
        freshness:
          warn_after: {count: 12, period: hour}
      - name: date_dim
        freshness: null
  - name: raw
    freshness:
      error_after: {count: 1, period: day}
    tables:
    - name: events
models:
  - name: not_a_source
    loaded_at_field: x
`
	got := yamlSources(content, "models/sources.yml")
	want := []sourceDef{
		{name: "star", path: "models/sources.yml", freshnessConfig: freshnessConfig{loadedAt: true}, tables: []sourceTable{
			{name: "claim_dim"},
			{name: "claim_fact", freshnessConfig: freshnessConfig{threshold: true}},
			{name: "date_dim", freshnessConfig: freshnessConfig{off: true}},
		}},
		{name: "raw", path: "models/sources.yml", freshnessConfig: freshnessConfig{threshold: true}, tables: []sourceTable{
			{name: "events"},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("yamlSources =\n%+v\nwant\n%+v", got, want)
	}

	star := got[0]
	var configs []freshnessConfig
	for _, tb := range star.tables {
		configs = append(configs, star.tableFreshness(tb))
	}
	if got, want := describeFreshness(configs), "warn/error on 1 of 3"; got != want {
		t.Errorf("describeFreshness(star) = %q, want %q", got, want)
	}
	if got, want := describeFreshness(configs[:1]), "loaded_at_field only"; got != want {
		t.Errorf("describeFreshness(claim_dim) = %q, want %q", got, want)
	}

	// a threshold without loaded_at_field is checked from warehouse metadata, so it counts
	raw := got[1]
	if got, want := describeFreshness([]freshnessConfig{raw.tableFreshness(raw.tables[0])}), "warn/error set"; got != want {
		t.Errorf("describeFreshness(raw.events) = %q, want %q", got, want)
	}
}

func TestFreshnessRequestArgs(t *testing.T) {
	r := freshnessRequest{selectors: []string{"source:star", "source:raw.events"}, target: "prod"}
	want := []string{"source", "freshness", "--select", "source:star source:raw.events", "--target", "prod"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("v1 args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "source:star source:raw.events", "--resource-type", "source", "--target", "prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v1 listArgs = %q, want %q", got, want)
	}

	r = freshnessRequest{selectors: []string{"source:star", "stg_orders"}, v2: true}
	if got, want := r.args(), []string{"freshness", "--select", "source:star stg_orders"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v2 args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "source:star stg_orders", "--resource-type", "source", "--resource-type", "model"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v2 listArgs = %q, want %q", got, want)
	}
}

func TestParseFreshnessModels(t *testing.T) {
	out := `12:00:01  Running with dbt=2.0.1
{"name": "stg_orders", "resource_type": "model", "original_file_path": "models/stg_orders.sql", "config": {"freshness": {"warn_after": {"count": 24, "period": "hour"}, "error_after": {"count": 2, "period": "day"}}}}
{"name": "stg_events", "resource_type": "model", "original_file_path": "models/stg_events.sql", "config": {"freshness": {"warn_after": {"count": null, "period": null}, "error_after": {"count": 30, "period": "minute"}}}}
{"name": "scheduled", "resource_type": "model", "original_file_path": "models/scheduled.sql", "config": {"freshness": {"build_after": {"count": 4, "period": "hour"}}}}
{"name": "plain", "resource_type": "model", "original_file_path": "models/plain.sql", "config": {"materialized": "view"}}
`
	models, listed, configs, other := parseFreshnessModels(out)
	want := []freshnessModel{
		{"stg_events", "models/stg_events.sql", "error 30m"},
		{"stg_orders", "models/stg_orders.sql", "warn 24h, error 2d"},
	}
	if !reflect.DeepEqual(models, want) {
		t.Errorf("models = %+v, want %+v", models, want)
	}
	if listed != 4 || configs != 4 || len(other) != 1 {
		t.Errorf("listed = %d, configs = %d, other = %q; want 4, 4 and the log line", listed, configs, other)
	}

	// without config in the output, models are counted but none can be listed
	if _, listed, configs, _ := parseFreshnessModels(`{"name": "a", "resource_type": "model"}`); listed != 1 || configs != 0 {
		t.Errorf("no config: listed = %d, configs = %d, want 1 and 0", listed, configs)
	}
}

func TestReadFreshnessResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sources.json")
	data := `{"results": [{"unique_id": "source.proj.star.claim_fact", "status": "warn", "max_loaded_at_time_ago_in_s": 93600}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readFreshnessResults(path, time.Now().Add(-time.Minute))
	if len(got) != 1 || got[0].Status != "warn" || got[0].ResourceType != "source" || resultName(got[0].UniqueID) != "star.claim_fact" || ui.Age(got[0].AgeSecs) != "1d 2h" {
		t.Errorf("results = %+v", got)
	}
	if got := readFreshnessResults(path, time.Now().Add(time.Minute)); got != nil {
		t.Errorf("results older than the run should be ignored, got %+v", got)
	}

	// freshness.json (v2) capitalises statuses and mixes models with sources
	path = filepath.Join(t.TempDir(), "freshness.json")
	data = `{"results": [{"unique_id": "model.proj.stg_orders", "resource_type": "model", "status": "Error", "max_loaded_at_time_ago_in_s": 7200},
		{"unique_id": "source.proj.raw.orders", "resource_type": "source", "status": "Pass"}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	got = readFreshnessResults(path, time.Now().Add(-time.Minute))
	if len(got) != 2 || got[0].Status != "error" || got[0].ResourceType != "model" || resultName(got[0].UniqueID) != "stg_orders" || got[1].Status != "pass" {
		t.Errorf("freshness.json results = %+v", got)
	}
}
