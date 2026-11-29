package main

import (
	"testing"
)

func TestWithLineage(t *testing.T) {
	var up, down depth
	if err := up.Set("true"); err != nil {
		t.Fatal(err)
	}
	if err := down.Set("2"); err != nil {
		t.Fatal(err)
	}
	if got, want := withLineage([]string{"a", "path:models/staging"}, up, down), "+a+2 +path:models/staging+2"; got != want {
		t.Errorf("withLineage = %q, want %q", got, want)
	}
	if err := up.Set("0"); err == nil {
		t.Error("depth.Set(\"0\") should fail")
	}
}

func TestExactAndFilterItems(t *testing.T) {
	files := []dbtFile{
		{Model: "stg_orders", Path: "models/staging/stg_orders.sql", Directory: "models/staging"},
		{Model: "stg_orders_v2", Path: "models/staging/stg_orders_v2.sql", Directory: "models/staging"},
		{Model: "fct_orders", Path: "models/marts/fct_orders.sql", Directory: "models/marts"},
	}
	if it, ok := exactItem(modelItems(files), "STG_ORDERS"); !ok || it.selector != "stg_orders" {
		t.Errorf("exactItem model = %+v, %v", it, ok)
	}
	if got := filterItems(modelItems(files), "staging"); len(got) != 2 {
		t.Errorf("filterItems by path matched %d, want 2", len(got))
	}
	dirs := dirItems(files)
	if it, ok := exactItem(dirs, `models\marts\`); !ok || it.selector != "path:models/marts" {
		t.Errorf("exactItem dir = %+v, %v", it, ok)
	}
}
