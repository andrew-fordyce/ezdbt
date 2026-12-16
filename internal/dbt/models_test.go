package dbt

import "testing"

func TestExactAndFilterItems(t *testing.T) {
	files := []File{
		{Model: "stg_orders", Path: "models/staging/stg_orders.sql", Directory: "models/staging"},
		{Model: "stg_orders_v2", Path: "models/staging/stg_orders_v2.sql", Directory: "models/staging"},
		{Model: "fct_orders", Path: "models/marts/fct_orders.sql", Directory: "models/marts"},
	}
	if item, ok := ExactItem(Models(files), "STG_ORDERS"); !ok || item.Selector != "stg_orders" {
		t.Errorf("ExactItem model = %+v, %v", item, ok)
	}
	if got := FilterItems(Models(files), "staging"); len(got) != 2 {
		t.Errorf("FilterItems by path matched %d, want 2", len(got))
	}
	if got := FilterItems(Models(files), `models\staging`); len(got) != 2 {
		t.Errorf("FilterItems by Windows path matched %d, want 2", len(got))
	}
	dirs := Dirs(files)
	if item, ok := ExactItem(dirs, `models\marts\`); !ok || item.Selector != "path:models/marts" {
		t.Errorf("ExactItem dir = %+v, %v", item, ok)
	}
}
