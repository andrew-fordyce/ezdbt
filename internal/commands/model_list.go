// model_list.go - model, directory and state-selector lists shared by model commands, and the
// picker that chooses from them.
package commands

import (
	"fmt"
	"strings"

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

// pick shows the list and asks which to verb ("run", "build", ...). Each picked ID becomes its
// item's selector, keeping any graph operators typed with it (+1, 1+, @1), and each ^ID becomes an
// exclude. ok is false when nothing goes ahead, with code the exit code to return.
func (l modelList) pick(verb string) (selectors, excludes []string, code int, ok bool) {
	if len(l.items) > 100 {
		ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(l.items), l.plural))
	}
	ui.Table("Available "+l.plural, l.headers, l.rows(), true)
	fmt.Println()
	ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
	ui.Say("DarkGray", "Add dbt's graph operators to an ID: +1 upstream, 1+ downstream, @1 downstream and all their parents.")
	ui.Say("DarkGray", "Example: 1 3-5 ^4 +6+")
	fmt.Println()
	line, got := ui.Prompt("Select " + l.plural + " to " + verb + " by ID")
	if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
		ui.Say("DarkGray", "Quit.")
		return nil, nil, 0, false
	}
	selected, excluded, reason := ui.ResolveSelectionNew(ui.ExpandAllSelection(line, len(l.items)), len(l.items))
	if reason != "" {
		ui.Say("Red", "Error: "+reason)
		return nil, nil, 1, false
	}
	if len(selected) == 0 {
		ui.Say("DarkGray", "Nothing selected.")
		return nil, nil, 0, false
	}
	for _, s := range selected {
		selectors = append(selectors, s.Prefix+l.items[s.Id-1].Selector+s.Suffix)
	}
	for _, e := range excluded {
		excludes = append(excludes, e.Prefix+l.items[e.Id-1].Selector+e.Suffix)
	}
	return selectors, excludes, 0, true
}

// appendSelectionFlags adds --select (each selector with -u / -d applied) and --exclude to args.
func appendSelectionFlags(args, selectors, excludes []string, up, down dbt.Depth) []string {
	if len(selectors) > 0 {
		args = append(args, "--select")
		for _, sel := range selectors {
			args = append(args, dbt.WithLineage([]string{sel}, up, down))
		}
	}
	if len(excludes) > 0 {
		args = append(args, "--exclude")
		args = append(args, excludes...)
	}
	return args
}
