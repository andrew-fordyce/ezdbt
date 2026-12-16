package ui

import "strings"

// PickItem is one selectable row in a command menu.
type PickItem struct {
	Name     string
	Selector string
	Search   string
	Kind     string
	Cells    []Cell
}

// ExactPickItem finds an item by name, ignoring case and a trailing slash.
func ExactPickItem(items []PickItem, arg string) (PickItem, bool) {
	arg = strings.TrimRight(arg, `/\`)
	for _, item := range items {
		if strings.EqualFold(item.Name, arg) {
			return item, true
		}
	}
	return PickItem{}, false
}

// FilterPickItems keeps items whose search text contains filter, ignoring case.
func FilterPickItems(items []PickItem, filter string) []PickItem {
	filter = strings.ToLower(filter)
	var kept []PickItem
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Search), filter) {
			kept = append(kept, item)
		}
	}
	return kept
}
