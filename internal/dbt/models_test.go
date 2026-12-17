package dbt

import (
	"strings"
	"testing"
)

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

func TestLayersAndRootFiles(t *testing.T) {
	files := []File{
		{Model: "stg_a", Directory: "models/staging/crm", Root: "models"},
		{Model: "stg_b", Directory: "models/staging", Root: "models"},
		{Model: "fct_c", Directory: "models/marts", Root: "models"},
		{Model: "loose", Directory: "models", Root: "models"},
		{Model: "other", Directory: "extra/x/y", Root: "extra"},
	}
	type row struct {
		name, detail string
		selectors    []string
	}
	var got []row
	for _, it := range Layers(files) {
		got = append(got, row{it.Name, it.Detail, it.Selectors()})
	}
	want := []row{
		{"extra/x", "1", []string{"path:extra/x"}},
		{"models/*", "1", []string{"loose"}},
		{"models/marts", "1", []string{"path:models/marts"}},
		{"models/staging", "2", []string{"path:models/staging"}},
	}
	if len(got) != len(want) {
		t.Fatalf("Layers = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].name != want[i].name || got[i].detail != want[i].detail || strings.Join(got[i].selectors, " ") != strings.Join(want[i].selectors, " ") {
			t.Errorf("Layers[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	dirs := Dirs(files)
	if it, ok := ExactItem(dirs, "models/*"); !ok || strings.Join(it.Selectors(), " ") != "loose" {
		t.Errorf("Dirs root row = %+v, %v; want models/* selecting loose by name", it, ok)
	}
	if it, ok := ExactItem(dirs, "models/staging/crm"); !ok || strings.Join(it.Selectors(), " ") != "path:models/staging/crm" {
		t.Errorf("Dirs nested row = %+v, %v", it, ok)
	}
}
