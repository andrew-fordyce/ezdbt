package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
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
}

func TestFreshnessRequestArgs(t *testing.T) {
	r := freshnessRequest{selectors: []string{"source:star", "source:raw.events"}, target: "prod"}
	want := []string{"source", "freshness", "--select", "source:star source:raw.events", "--target", "prod"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestReadFreshnessResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sources.json")
	data := `{"results": [{"unique_id": "source.proj.star.claim_fact", "status": "warn", "max_loaded_at_time_ago_in_s": 93600}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readFreshnessResults(path, time.Now().Add(-time.Minute))
	if len(got) != 1 || got[0].Status != "warn" || sourceTableName(got[0].UniqueID) != "star.claim_fact" || age(got[0].AgeSecs) != "1d 2h" {
		t.Errorf("results = %+v", got)
	}
	if got := readFreshnessResults(path, time.Now().Add(time.Minute)); got != nil {
		t.Errorf("results older than the run should be ignored, got %+v", got)
	}
}
