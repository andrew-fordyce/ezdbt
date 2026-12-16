package ui

import "testing"

func TestPickItems(t *testing.T) {
	items := []PickItem{
		{Name: "stg_orders", Search: "stg_orders models/staging"},
		{Name: "fct_orders", Search: "fct_orders models/marts"},
	}
	if item, ok := ExactPickItem(items, "STG_ORDERS"); !ok || item.Name != "stg_orders" {
		t.Errorf("ExactPickItem = %+v, %v", item, ok)
	}
	if got := FilterPickItems(items, "marts"); len(got) != 1 || got[0].Name != "fct_orders" {
		t.Errorf("FilterPickItems = %+v", got)
	}
}
