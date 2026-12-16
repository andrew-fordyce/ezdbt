package dbt

// StateSelectors is the --state pick list: dbt's state: selectors, followed by result: selectors
// when run_results.json is available in the state folder.
func StateSelectors(results bool) []Item {
	selectors := [][2]string{
		{"state:modified", "new, plus anything changed: its SQL, config, or the macros and vars it uses"},
		{"state:new", "not in the manifest: added since"},
		{"state:old", "already in the manifest"},
		{"state:unmodified", "in the manifest and unchanged"},
	}
	if results {
		selectors = append(selectors, [][2]string{
			{"result:error", "errored in the last command"},
			{"result:fail", "tests that failed"},
			{"result:warn", "tests that warned"},
			{"result:skipped", "skipped because something upstream errored or failed"},
			{"result:success", "models, seeds and snapshots that succeeded"},
			{"result:pass", "tests that passed"},
		}...)
	}
	items := make([]Item, len(selectors))
	for i, selector := range selectors {
		items[i] = Item{Name: selector[0], Selector: selector[0], Search: selector[0], Detail: selector[1]}
	}
	return items
}
