// model_list.go - model, directory and state-selector lists shared by model commands.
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
