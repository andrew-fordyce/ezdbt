package dbt

import (
	"reflect"
	"testing"
)

func TestParseListOutput(t *testing.T) {
	out := "10:00:01  Running with dbt=1.8.0\r\n" +
		`{"name": "stg_orders", "resource_type": "model", "original_file_path": "models/staging/stg_orders.sql"}` + "\r\n" +
		`10:00:02  {"name": "not_null_stg_orders_id", "resource_type": "test", "original_file_path": "models/staging/schema.yml"}` + "\n" +
		`{"info": {"name": "ListCmdOut"}, "data": {"msg": "{\"name\": \"orders\", \"resource_type\": \"seed\", \"original_file_path\": \"seeds/orders.csv\"}"}}` + "\n" +
		`{"info": {"name": "MainReportVersion"}, "data": {"version": "1.8.0"}}` + "\n"
	nodes, other := ParseListOutput(out)
	want := []ListNode{
		{Type: "model", Name: "stg_orders", Path: "models/staging/stg_orders.sql"},
		{Type: "test", Name: "not_null_stg_orders_id", Path: "models/staging/schema.yml"},
		{Type: "seed", Name: "orders", Path: "seeds/orders.csv"},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Errorf("nodes = %+v, want %+v", nodes, want)
	}
	if len(other) != 2 {
		t.Errorf("other = %q, want the two log lines", other)
	}
}

func TestResourceTypes(t *testing.T) {
	if got, want := ResourceTypes("Models, test"), []string{"model", "test"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ResourceTypes = %q, want %q", got, want)
	}
}
