package commands

import (
	"reflect"
	"testing"
)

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

	if _, listed, configs, _ := parseFreshnessModels(`{"name": "a", "resource_type": "model"}`); listed != 1 || configs != 0 {
		t.Errorf("no config: listed = %d, configs = %d, want 1 and 0", listed, configs)
	}
}
