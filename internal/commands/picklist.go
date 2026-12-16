// package commands

// import (
// 	"ezdbt/internal/dbt"
// 	"ezdbt/internal/ui"
// )
// // ---------- what to pick from ----------

// // pickItem is one row of a model list: a model, or a directory of models.
// type pickItem struct {
// 	name     string // what an exact positional argument is compared with
// 	selector string // what goes into --select
// 	search   string // what a text filter is matched against
// 	kind     string // the resource type, where one list mixes several (show)
// 	cells    []ui.Cell
// }

// // // modelList is what a command offers to pick from: single models, or directories of models.
// // type modelList struct {
// // 	items    []pickItem
// // 	singular string // "model" or "directory"
// // 	plural   string // "models" or "directories"
// // 	headers  []string
// // }

// type modelList struct {
// 	items    []dbt.Item
// 	singular, plural string
// 	headers  []string
// }

// func (l modelList) rows() [][]ui.Cell {
// 	rows := make([][]ui.Cell, len(l.items))
// 	for i, it := range l.items {
// 		rows[i] = []ui.Cell{{Text: it.Name}, {Text: it.Detail, Color: "DarkGray"}}
// 	}
// 	return rows
// }

// // listModels builds the list for files: one row per model, or with dirs one row per directory
// // (selected as path:dir, which dbt expands to every model under it).
// func listModels(files []File, dirs bool) modelList {
// 	if dirs {
// 		return modelList{dirItems(files), "directory", "directories", []string{"Directory", "Models"}}
// 	}
// 	return modelList{modelItems(files), "model", "models", []string{"Model", "Directory"}}

// }

// // rows is the list as table rows.
// func (l modelList) rows() [][]ui.Cell {
// 	rows := make([][]ui.Cell, len(l.items))
// 	for i, it := range l.items {
// 		rows[i] = it.cells
// 	}
// 	return rows
// }

// picklist.go - what a command offers to pick from, and how it is shown as a table.
package commands

import (
	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// modelList is what a command offers to pick from: models, directories, or state selectors.
type modelList struct {
	items      []dbt.Item
	singular   string // "model", "directory" or "state selector"
	plural     string
	headers    []string
	extraCells [][]ui.Cell
}

// listModels builds the list for files: one row per model, or with dirs one row per directory.
func listModels(files []dbt.File, dirs bool) modelList {
	if dirs {
		return modelList{items: dbt.Dirs(files), singular: "directory", plural: "directories", headers: []string{"Directory", "Models"}}
	}
	return modelList{items: dbt.Models(files), singular: "model", plural: "models", headers: []string{"Model", "Directory"}}
}

// stateList is the --state pick list.
func stateList(results bool) modelList {
	return modelList{items: dbt.StateSelectors(results), singular: "state selector", plural: "state selectors", headers: []string{"Selector", "Selects"}}
}

// rows is the list as table rows.
func (l modelList) rows() [][]ui.Cell {
	rows := make([][]ui.Cell, len(l.items))
	for i, it := range l.items {
		rows[i] = []ui.Cell{{Text: it.Name}, {Text: it.Detail, Color: "DarkGray"}}
		if i < len(l.extraCells) {
			rows[i] = append(rows[i], l.extraCells[i]...)
		}
	}
	return rows
}
