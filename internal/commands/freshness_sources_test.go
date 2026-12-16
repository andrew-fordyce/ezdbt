package commands

import (
	"reflect"
	"testing"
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
	for _, table := range star.tables {
		configs = append(configs, star.tableFreshness(table))
	}
	if got, want := describeFreshness(configs), "warn/error on 1 of 3"; got != want {
		t.Errorf("describeFreshness(star) = %q, want %q", got, want)
	}
	if got, want := describeFreshness(configs[:1]), "loaded_at_field only"; got != want {
		t.Errorf("describeFreshness(claim_dim) = %q, want %q", got, want)
	}

	raw := got[1]
	if got, want := describeFreshness([]freshnessConfig{raw.tableFreshness(raw.tables[0])}), "warn/error set"; got != want {
		t.Errorf("describeFreshness(raw.events) = %q, want %q", got, want)
	}
}
